package setup

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// SkillInstaller writes skill payloads into the user's Claude Code skills
// directory.
//
// Two rules govern everything here, both from design §7:
//   - a payload whose checksum does not match the manifest is never written;
//   - a file that already exists is copied to the backup directory before it is
//     replaced, even though the planner should already have excluded
//     user-owned skills. Defence in depth: the cost of a redundant backup is a
//     few kilobytes, the cost of a missing one is somebody's work.
type SkillInstaller struct {
	// Payloads is the filesystem holding skill content, rooted so manifest
	// paths resolve directly.
	Payloads fs.FS
	// SkillsDir is the target directory, normally ~/.claude/skills.
	SkillsDir string
	// BackupDir is where pre-existing files are copied before replacement.
	BackupDir string

	now func() time.Time
}

// NewSkillInstaller returns an installer writing into skillsDir, backing up to
// backupDir.
func NewSkillInstaller(payloads fs.FS, skillsDir, backupDir string) *SkillInstaller {
	return &SkillInstaller{
		Payloads:  payloads,
		SkillsDir: skillsDir,
		BackupDir: backupDir,
		now:       time.Now,
	}
}

// TargetDir is where a skill's files live once installed.
func (si *SkillInstaller) TargetDir(skillID string) string {
	return filepath.Join(si.SkillsDir, skillID)
}

// Exists reports whether a skill directory is already on disk. The planner uses
// this together with install state to tell "we put it there" from "it was
// already there".
func (si *SkillInstaller) Exists(skillID string) bool {
	info, err := os.Stat(si.TargetDir(skillID))
	return err == nil && info.IsDir()
}

// Install writes one skill, verifying its checksum first.
func (si *SkillInstaller) Install(s Skill) error {
	data, err := fs.ReadFile(si.Payloads, s.Path)
	if err != nil {
		return fmt.Errorf("read payload for %q: %w", s.ID, err)
	}

	if err := verifyChecksum(data, s.SHA256, s.ID); err != nil {
		return err
	}

	target := filepath.Join(si.TargetDir(s.ID), filepath.Base(s.Path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(target), err)
	}

	if err := si.backup(target); err != nil {
		return err
	}
	return writeFileAtomic(target, data)
}

// Remove deletes a skill directory Atelier installed. The caller is responsible
// for confirming ownership through install state first.
func (si *SkillInstaller) Remove(skillID string) error {
	dir := si.TargetDir(skillID)
	if dir == "" || dir == si.SkillsDir {
		return fmt.Errorf("refusing to remove %q", dir)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("remove %s: %w", dir, err)
	}
	return nil
}

// backup copies path into the backup directory when it already exists.
func (si *SkillInstaller) backup(path string) error {
	src, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("open %s for backup: %w", path, err)
	}
	defer src.Close()

	if si.BackupDir == "" {
		return fmt.Errorf("refusing to replace %s with no backup directory configured", path)
	}
	if err := os.MkdirAll(si.BackupDir, 0o755); err != nil {
		return fmt.Errorf("create backup directory: %w", err)
	}

	dst, err := os.Create(filepath.Join(si.BackupDir, filepath.Base(path)))
	if err != nil {
		return fmt.Errorf("create backup file: %w", err)
	}
	defer dst.Close()

	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("write backup: %w", err)
	}
	return nil
}

// writeFileAtomic writes data to path through a temp file and a rename, so an
// interrupted install never leaves a half-written skill behind.
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".skill-*")
	if err != nil {
		return fmt.Errorf("create temp file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return fmt.Errorf("replace %s: %w", path, err)
	}
	return nil
}

// DefaultSkillsDir returns ~/.claude/skills.
func DefaultSkillsDir() string { return userPath(os.UserHomeDir, ".claude", "skills") }

// DefaultBackupDir returns a timestamped directory under ~/.atelier/backups.
func DefaultBackupDir(at time.Time) string {
	return userPath(os.UserHomeDir, ".atelier", "backups", at.Format("20060102-150405"))
}

// userPath joins parts under the user's home directory, or returns "" when the
// home directory cannot be resolved.
func userPath(homeDir func() (string, error), parts ...string) string {
	home, err := homeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(append([]string{home}, parts...)...)
}
