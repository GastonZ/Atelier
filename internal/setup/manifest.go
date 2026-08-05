package setup

import (
	"fmt"
	"path"
	"strings"

	"gopkg.in/yaml.v3"
)

// ParseManifest decodes and fully validates a manifest document.
//
// Validation is deliberately strict and total: a document that is not
// completely well-formed is refused outright rather than partially honoured.
// Every rule here exists because the alternative is the engine doing something
// the maintainer did not intend on somebody else's machine.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if err := yaml.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("parse manifest: %w", err)
	}
	if err := m.validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// validate runs every structural rule. Ordering matters only for error quality:
// identity problems are reported before the references that depend on them.
func (m Manifest) validate() error {
	if m.SchemaVersion != currentManifestSchema {
		return fmt.Errorf("unsupported schema version %d (this build reads %d)",
			m.SchemaVersion, currentManifestSchema)
	}
	if err := m.validateTools(); err != nil {
		return err
	}
	if err := m.validateSkills(); err != nil {
		return err
	}
	if err := m.validateConfigs(); err != nil {
		return err
	}
	if err := m.validatePacks(); err != nil {
		return err
	}
	return m.validateNoCycles()
}

// validateConfigs mirrors skill validation: content-addressed, path-confined.
func (m Manifest) validateConfigs() error {
	seen := make(map[string]bool, len(m.Configs))
	for i, c := range m.Configs {
		if c.ID == "" {
			return fmt.Errorf("configs[%d]: id must not be empty", i)
		}
		if seen[c.ID] {
			return fmt.Errorf("configs[%d]: duplicate config id %q", i, c.ID)
		}
		seen[c.ID] = true

		if c.Label == "" {
			return fmt.Errorf("config %q: label must not be empty", c.ID)
		}
		if err := validateRelPath(c.Path); err != nil {
			return fmt.Errorf("config %q: %w", c.ID, err)
		}
		if !isSHA256(c.SHA256) {
			return fmt.Errorf("config %q: sha256 must be 64 hex characters", c.ID)
		}
	}
	return nil
}

func (m Manifest) validateTools() error {
	seen := make(map[string]bool, len(m.Tools))
	for i, t := range m.Tools {
		if t.ID == "" {
			return fmt.Errorf("tools[%d]: id must not be empty", i)
		}
		if seen[t.ID] {
			return fmt.Errorf("tools[%d]: duplicate tool id %q", i, t.ID)
		}
		seen[t.ID] = true

		if t.Label == "" {
			return fmt.Errorf("tool %q: label must not be empty", t.ID)
		}
		if t.Detect.IsZero() {
			return fmt.Errorf("tool %q: detect probe is required", t.ID)
		}
		// The typed-action contract (§5.1): not zero, not two.
		if n := t.Install.count(); n != 1 {
			return fmt.Errorf("tool %q: exactly one install action required, found %d", t.ID, n)
		}
		if t.Auth != nil {
			if t.Auth.Login.IsZero() {
				return fmt.Errorf("tool %q: auth requires a login probe", t.ID)
			}
			if t.Auth.Verify.IsZero() {
				return fmt.Errorf("tool %q: auth requires a verify probe", t.ID)
			}
		}
		if t.Launcher != nil && t.Launcher.Command == "" {
			return fmt.Errorf("tool %q: launcher requires a command", t.ID)
		}
		if err := validateRelease(t.Install.Release); err != nil {
			return fmt.Errorf("tool %q: %w", t.ID, err)
		}
		for j, p := range t.Plugins {
			if p.Marketplace == "" || p.ID == "" {
				return fmt.Errorf("tool %q: plugins[%d] needs both a marketplace and an id", t.ID, j)
			}
		}
		if t.Instructions != "" {
			if err := validateRelPath(t.Instructions); err != nil {
				return fmt.Errorf("tool %q: instructions %w", t.ID, err)
			}
		}
	}

	// References are checked in a second pass so forward references are legal.
	for _, t := range m.Tools {
		for _, dep := range t.Requires {
			if !seen[dep] {
				return fmt.Errorf("tool %q: requires unknown tool %q", t.ID, dep)
			}
			if dep == t.ID {
				return fmt.Errorf("tool %q: dependency cycle (requires itself)", t.ID)
			}
		}
	}
	return nil
}

func (m Manifest) validateSkills() error {
	seen := make(map[string]bool, len(m.Skills))
	for i, s := range m.Skills {
		if s.ID == "" {
			return fmt.Errorf("skills[%d]: id must not be empty", i)
		}
		if seen[s.ID] {
			return fmt.Errorf("skills[%d]: duplicate skill id %q", i, s.ID)
		}
		seen[s.ID] = true

		if s.Label == "" {
			return fmt.Errorf("skill %q: label must not be empty", s.ID)
		}
		if err := validateRelPath(s.Path); err != nil {
			return fmt.Errorf("skill %q: %w", s.ID, err)
		}
		if !isSHA256(s.SHA256) {
			return fmt.Errorf("skill %q: sha256 must be 64 hex characters", s.ID)
		}
	}
	return nil
}

func (m Manifest) validatePacks() error {
	seen := make(map[string]bool, len(m.Packs))
	for i, p := range m.Packs {
		if p.ID == "" {
			return fmt.Errorf("packs[%d]: id must not be empty", i)
		}
		if seen[p.ID] {
			return fmt.Errorf("packs[%d]: duplicate pack id %q", i, p.ID)
		}
		seen[p.ID] = true

		if p.Label == "" {
			return fmt.Errorf("pack %q: label must not be empty", p.ID)
		}
		for _, id := range p.Tools {
			if _, ok := m.Tool(id); !ok {
				return fmt.Errorf("pack %q: references unknown tool %q", p.ID, id)
			}
		}
		for _, id := range p.Skills {
			if _, ok := m.Skill(id); !ok {
				return fmt.Errorf("pack %q: references unknown skill %q", p.ID, id)
			}
		}
		for _, id := range p.Configs {
			if _, ok := m.Config(id); !ok {
				return fmt.Errorf("pack %q: references unknown config %q", p.ID, id)
			}
		}
	}
	return nil
}

// validateRelease checks a GitHub release action.
//
// Repo must be a plain "owner/name" pair: the download URL is built from it, so
// anything else would let a manifest reach a host of its choosing. Every other
// field names a file inside the release, confined by the same path rules.
func validateRelease(r *GitHubRelease) error {
	if r == nil {
		return nil
	}
	parts := strings.Split(r.Repo, "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fmt.Errorf(`github_release repo must be "owner/name", got %q`, r.Repo)
	}
	for _, part := range parts {
		if strings.ContainsAny(part, `:@\?#`) || strings.Contains(part, "..") {
			return fmt.Errorf("github_release repo %q contains an illegal character", r.Repo)
		}
	}
	for label, value := range map[string]string{
		"asset":     r.Asset,
		"checksums": r.Checksums,
		"binary":    r.Binary,
	} {
		if value == "" {
			return fmt.Errorf("github_release %s must not be empty", label)
		}
		if err := validateRelPath(value); err != nil {
			return fmt.Errorf("github_release %s %w", label, err)
		}
	}
	return nil
}

// validateNoCycles rejects circular dependencies, which would otherwise make
// ResolveTools non-terminating.
func (m Manifest) validateNoCycles() error {
	const (
		white = 0 // unvisited
		grey  = 1 // on the current DFS stack
		black = 2 // fully explored
	)
	colour := make(map[string]int, len(m.Tools))

	var visit func(id string) error
	visit = func(id string) error {
		switch colour[id] {
		case grey:
			return fmt.Errorf("tool %q: dependency cycle", id)
		case black:
			return nil
		}
		colour[id] = grey
		tool, ok := m.Tool(id)
		if ok {
			for _, dep := range tool.Requires {
				if err := visit(dep); err != nil {
					return err
				}
			}
		}
		colour[id] = black
		return nil
	}

	for _, t := range m.Tools {
		if err := visit(t.ID); err != nil {
			return err
		}
	}
	return nil
}

// ResolveTools returns every tool a pack needs — those it names plus their
// transitive dependencies — ordered so that no tool appears before something it
// requires. The runner executes the result top to bottom.
func (m Manifest) ResolveTools(pack Pack) ([]Tool, error) {
	var (
		ordered []Tool
		emitted = make(map[string]bool, len(m.Tools))
		onStack = make(map[string]bool, len(m.Tools))
	)

	var visit func(id string) error
	visit = func(id string) error {
		if emitted[id] {
			return nil
		}
		if onStack[id] {
			return fmt.Errorf("tool %q: dependency cycle", id)
		}
		tool, ok := m.Tool(id)
		if !ok {
			return fmt.Errorf("pack %q: references unknown tool %q", pack.ID, id)
		}

		onStack[id] = true
		for _, dep := range tool.Requires {
			if err := visit(dep); err != nil {
				return err
			}
		}
		delete(onStack, id)

		emitted[id] = true
		ordered = append(ordered, tool)
		return nil
	}

	for _, id := range pack.Tools {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return ordered, nil
}

// ResolveSkills returns the skills a pack names, in manifest order.
func (m Manifest) ResolveSkills(pack Pack) ([]Skill, error) {
	skills := make([]Skill, 0, len(pack.Skills))
	for _, id := range pack.Skills {
		s, ok := m.Skill(id)
		if !ok {
			return nil, fmt.Errorf("pack %q: references unknown skill %q", pack.ID, id)
		}
		skills = append(skills, s)
	}
	return skills, nil
}

// validateRelPath refuses anything that could reach outside the intended
// directory: absolute paths, Windows volume prefixes, and any ".." segment.
// Manifest paths are relative and use forward slashes.
func validateRelPath(p string) error {
	if p == "" {
		return fmt.Errorf("path must not be empty")
	}
	if strings.ContainsRune(p, '\\') {
		return fmt.Errorf("path must use forward slashes: %q", p)
	}
	if path.IsAbs(p) {
		return fmt.Errorf("path must be relative: %q", p)
	}
	// "C:/..." is not absolute under path.IsAbs, but it is a volume reference.
	if i := strings.IndexRune(p, ':'); i != -1 {
		return fmt.Errorf("path must not contain a volume reference: %q", p)
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return fmt.Errorf("path must not escape the repository: %q", p)
		}
	}
	return nil
}

// isSHA256 reports whether s is exactly 64 lowercase-or-uppercase hex digits.
func isSHA256(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9',
			r >= 'a' && r <= 'f',
			r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}
