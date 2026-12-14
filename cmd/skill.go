package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// SkillDoc is the bundled skill/SKILL.md, set by main from its go:embed value.
// Keeping it here (instead of embedding a second copy) means the installed
// skill is exactly the file the repository ships.
var SkillDoc string

func init() {
	Register(&Command{
		Domain:  "skill",
		Name:    "install",
		Usage:   "skill install [--dir PATH] [--force] [--print]",
		Summary: "Install the bundled SKILL.md into an agent skill directory",
		Risk:    RiskWrite,
		Flags: []Flag{
			{Name: "dir", Type: FlagString, Usage: "skill root directory (default: ~/.claude/skills, else ~/.config/seafile-cli/skills)"},
			{Name: "force", Type: FlagBool, Usage: "overwrite an existing SKILL.md"},
			{Name: "print", Type: FlagBool, Usage: "print SKILL.md to stdout instead of writing it"},
		},
		Run: runSkillInstall,
	})
}

func runSkillInstall(c *Context) error {
	const usage = "usage: skill install [--dir PATH] [--force] [--print]"
	if len(c.Args) != 0 {
		return Usagef(usage)
	}
	if SkillDoc == "" {
		return errors.New("bundled SKILL.md is empty")
	}
	if c.Bool("print") {
		_, err := io.WriteString(c.Out, SkillDoc)
		return err
	}
	root := c.Str("dir")
	if root == "" {
		var err error
		root, err = skillInstallRoot()
		if err != nil {
			return err
		}
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("resolve skill directory %q: %w", root, err)
	}
	path := filepath.Join(absRoot, "seafile-cli", "SKILL.md")
	if c.DryRun {
		fmt.Fprintln(c.Out, path)
		return nil
	}
	if _, err := os.Stat(path); err == nil {
		if !c.Bool("force") {
			return Usagef("SKILL.md already exists at %s; pass --force to overwrite", path)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("check %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create skill directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(SkillDoc), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	fmt.Fprintln(c.Out, path)
	return nil
}

// skillInstallRoot picks the default skill root: ~/.claude/skills when the
// agent's ~/.claude directory exists, otherwise ~/.config/seafile-cli/skills.
func skillInstallRoot() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home directory: %w", err)
	}
	claudeDir := filepath.Join(home, ".claude")
	if info, err := os.Stat(claudeDir); err == nil && info.IsDir() {
		return filepath.Join(claudeDir, "skills"), nil
	}
	return filepath.Join(home, ".config", "seafile-cli", "skills"), nil
}
