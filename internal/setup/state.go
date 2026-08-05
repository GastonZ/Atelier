package setup

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// currentStateSchema is the only installed-state version this build reads.
const currentStateSchema = 1

// InstalledTool records a tool Atelier installed.
type InstalledTool struct {
	ID          string    `json:"id"`
	Version     string    `json:"version,omitempty"`
	InstalledAt time.Time `json:"installed_at"`
}

// InstalledSkill records a skill Atelier installed, with the checksum that was
// verified at install time.
type InstalledSkill struct {
	ID          string    `json:"id"`
	SHA256      string    `json:"sha256"`
	InstalledAt time.Time `json:"installed_at"`
}

// State is what Atelier installed, persisted at ~/.atelier/installed.json.
//
// This file is what makes it possible to tell Atelier-owned files from files
// the user already had. Without it there is no safe way to install into a live
// ~/.claude, because "this directory exists" cannot be distinguished from
// "I put this directory here". See design §6.1 and §7.
type State struct {
	SchemaVersion   int              `json:"schema_version"`
	ManifestVersion string           `json:"manifest_version,omitempty"`
	Pack            string           `json:"pack,omitempty"`
	Tools           []InstalledTool  `json:"tools,omitempty"`
	Skills          []InstalledSkill `json:"skills,omitempty"`
}

// NewState returns an empty state at the current schema version.
func NewState() State { return State{SchemaVersion: currentStateSchema} }

// Installed reports whether setup has ever completed on this machine. It is the
// signal the welcome screen uses to decide whether to promote first-run setup.
func (s State) Installed() bool { return len(s.Tools) > 0 || len(s.Skills) > 0 }

// OwnsTool reports whether Atelier installed the given tool.
func (s State) OwnsTool(id string) (InstalledTool, bool) {
	for _, t := range s.Tools {
		if t.ID == id {
			return t, true
		}
	}
	return InstalledTool{}, false
}

// OwnsSkill reports whether Atelier installed the given skill.
func (s State) OwnsSkill(id string) (InstalledSkill, bool) {
	for _, sk := range s.Skills {
		if sk.ID == id {
			return sk, true
		}
	}
	return InstalledSkill{}, false
}

// RecordTool adds or updates a tool entry.
func (s *State) RecordTool(id, version string, at time.Time) {
	for i, t := range s.Tools {
		if t.ID == id {
			s.Tools[i] = InstalledTool{ID: id, Version: version, InstalledAt: at}
			return
		}
	}
	s.Tools = append(s.Tools, InstalledTool{ID: id, Version: version, InstalledAt: at})
}

// RecordSkill adds or updates a skill entry.
func (s *State) RecordSkill(id, sha string, at time.Time) {
	for i, sk := range s.Skills {
		if sk.ID == id {
			s.Skills[i] = InstalledSkill{ID: id, SHA256: sha, InstalledAt: at}
			return
		}
	}
	s.Skills = append(s.Skills, InstalledSkill{ID: id, SHA256: sha, InstalledAt: at})
}

// ForgetSkill drops a skill entry, for removal from the catalog.
func (s *State) ForgetSkill(id string) {
	out := s.Skills[:0]
	for _, sk := range s.Skills {
		if sk.ID != id {
			out = append(out, sk)
		}
	}
	s.Skills = out
}

// DefaultStatePath returns ~/.atelier/installed.json, or "" if the home
// directory cannot be resolved.
func DefaultStatePath() string { return statePath(os.UserHomeDir) }

// statePath is the testable core of DefaultStatePath.
func statePath(homeDir func() (string, error)) string {
	home, err := homeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".atelier", "installed.json")
}

// LoadState reads the install state from path.
//
// A missing file is not an error — it means setup has never run, which is the
// normal first-launch condition. A corrupt file *is* an error: silently
// treating it as empty would make Atelier forget what it owns and start
// overwriting the user's own files.
func LoadState(path string) (State, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return NewState(), nil
		}
		return NewState(), err
	}

	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return NewState(), fmt.Errorf("parse install state: %w", err)
	}
	if s.SchemaVersion != currentStateSchema {
		return NewState(), fmt.Errorf("unsupported install state schema version %d (this build reads %d)",
			s.SchemaVersion, currentStateSchema)
	}
	return s, nil
}

// SaveState writes the install state to path atomically (temp file + rename),
// creating the parent directory when needed.
func SaveState(path string, s State) error {
	if path == "" {
		return errors.New("install state path is empty")
	}
	s.SchemaVersion = currentStateSchema

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode install state: %w", err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, ".installed-*.json")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpName := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("write install state: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close install state: %w", err)
	}

	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("replace install state: %w", err)
	}
	return nil
}
