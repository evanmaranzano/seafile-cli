package main

import (
	_ "embed"
	"os"

	"github.com/evanmaranzano/seafile-cli/cmd"
)

// version is stamped at build time with -X main.version=<version>.
var version = "dev"

// commit is stamped at build time with -X main.commit=<commit>.
var commit = "none"

// skillDoc is the SKILL.md shipped inside the binary. It is embedded here
// because go:embed paths are relative to the file that holds the directive.
//
//go:embed skill/SKILL.md
var skillDoc string

func main() {
	cmd.Version = version
	cmd.Commit = commit
	cmd.SkillDoc = skillDoc
	os.Exit(cmd.Execute(os.Args[1:], os.Stdout, os.Stderr))
}
