// Package cmd defines the command registry contract shared by every command file.
package cmd

import (
	"fmt"
	"io"

	"github.com/evanmaranzano/seafile-cli/internal/api"
)

// Risk classifies a command for the --yes gate.
type Risk int

const (
	RiskRead Risk = iota
	RiskWrite
	RiskHighWrite // deleting data, must pass --yes
)

func (r Risk) String() string {
	switch r {
	case RiskRead:
		return "read"
	case RiskWrite:
		return "write"
	default:
		return "high-risk-write"
	}
}

// FlagType is the type of a command flag.
type FlagType int

const (
	FlagString FlagType = iota
	FlagBool
	FlagInt
)

// Flag declares one command flag.
type Flag struct {
	Name     string // without leading dashes
	Short    string // optional single letter
	Type     FlagType
	Default  string
	Usage    string
	Required bool
}

// Command is one CLI command.
type Command struct {
	Domain  string // repo, file, search, share, star, history, trash, account, auth
	Name    string // list, info, download, ...
	Usage   string // "repo list [flags]"
	Summary string
	Risk    Risk
	Flags   []Flag
	Run     func(c *Context) error
}

// Context is what a command's Run receives.
type Context struct {
	Cmd    *Command
	Args   []string          // positional args after the command
	Flags  map[string]string // resolved flag values
	API    api.API
	Server string
	Token  string
	JSON   bool
	JQ     string
	DryRun bool
	Yes    bool
	Out    io.Writer
	Err    io.Writer
}

func (c *Context) Str(name string) string { return c.Flags[name] }
func (c *Context) Bool(name string) bool  { return c.Flags[name] == "true" }
func (c *Context) Int(name string) int {
	var n int
	for _, ch := range c.Flags[name] {
		if ch < '0' || ch > '9' {
			return 0
		}
		n = n*10 + int(ch-'0')
	}
	return n
}

// registry holds every command registered by its file's init().
var registry []*Command

// Register adds a command to the registry. Call it from init() in the command's file.
func Register(c *Command) { registry = append(registry, c) }

// UsageError makes Execute exit 2 instead of 1.
type UsageError struct{ Msg string }

func (e *UsageError) Error() string { return e.Msg }

// Usagef builds a UsageError.
func Usagef(format string, a ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, a...)}
}
