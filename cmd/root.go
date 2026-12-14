package cmd

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"

	"github.com/itchyny/gojq"

	"github.com/evanmaranzano/seafile-cli/internal/api"
	"github.com/evanmaranzano/seafile-cli/internal/cli"
	"github.com/evanmaranzano/seafile-cli/internal/model"
)

// Version is the CLI version, stamped by main from the build-time
// -X main.version value.
var Version = "dev"

// Commit is the source revision, stamped by main from the build-time
// -X main.commit value.
var Commit = "none"

func userAgent() string { return "seafile-cli/" + Version }

// printVersion writes the one-line version string. It never touches the
// config file or the network, so it works before the CLI is configured.
func printVersion(w io.Writer) {
	fmt.Fprintf(w, "seafile-cli %s (%s)\n", Version, Commit)
}

func init() {
	Register(&Command{
		Domain:  "version",
		Name:    "version",
		Usage:   "version",
		Summary: "Print the CLI version",
		Risk:    RiskRead,
		Run: func(c *Context) error {
			printVersion(c.Out)
			return nil
		},
	})
}

// newAPIClient builds the Seafile client. Tests swap it for a fake.
var newAPIClient = func(opts api.Options) api.API { return api.New(opts) }

// stdinReader is where "--token -" reads the token from.
var stdinReader io.Reader = os.Stdin

var globalFlags = []Flag{
	{Name: "server", Type: FlagString, Usage: "Seafile server URL (env SEAFILE_SERVER)"},
	{Name: "token", Type: FlagString, Usage: "account token, or - to read it from stdin (env SEAFILE_TOKEN)"},
	{Name: "config", Type: FlagString, Usage: "config file path (default: the platform config directory)"},
	{Name: "json", Type: FlagBool, Usage: "print JSON"},
	{Name: "jq", Type: FlagString, Usage: "apply a jq expression (implies --json)"},
	{Name: "dry-run", Type: FlagBool, Usage: "print each request instead of sending it"},
	{Name: "yes", Type: FlagBool, Usage: "confirm a high-risk command"},
	{Name: "verbose", Type: FlagBool, Usage: "log requests to stderr"},
	{Name: "version", Type: FlagBool, Usage: "print the version and exit"},
	{Name: "help", Short: "h", Type: FlagBool, Usage: "show help"},
}

// domainOrder is the order domains appear in help output.
var domainOrder = []string{"auth", "repo", "file", "search", "share", "star", "history", "trash", "account", "skill", "version"}

var domainSummaries = map[string]string{
	"auth":    "sign in, show the account, sign out",
	"repo":    "list, inspect and manage libraries",
	"file":    "browse, download, upload and organize files",
	"search":  "search files by name",
	"share":   "create and manage share links",
	"star":    "star and unstar files",
	"history": "file revision history",
	"trash":   "browse and restore deleted items",
	"account": "account information and quota",
	"skill":   "install the bundled agent skill",
	"version": "print the CLI version",
	"schema":  "show command usage, risk and flags",
}

type invocation struct {
	cmd   *Command
	pos   []string
	flags map[string]string
}

// argSpec is the positional-argument range a command accepts. Execute checks
// it before credentials so a malformed invocation always exits 2, never 1.
// The entries mirror the argument checks in each command's Run.
type argSpec struct {
	min, max int
}

var commandArgs = map[string]argSpec{
	"account.info":    {0, 0},
	"account.quota":   {0, 0},
	"auth.login":      {0, 0},
	"auth.logout":     {0, 0},
	"auth.whoami":     {0, 0},
	"file.download":   {2, 2},
	"file.list":       {1, 2},
	"file.mkdir":      {2, 2},
	"file.move":       {3, 3},
	"file.mv":         {3, 3},
	"file.rm":         {2, 2},
	"file.stat":       {2, 2},
	"file.upload":     {2, 3},
	"history.list":    {2, 2},
	"repo.create":     {1, 1},
	"repo.info":       {1, 1},
	"repo.list":       {0, 0},
	"repo.remove":     {1, 1},
	"repo.rename":     {2, 2},
	"search.search":   {1, 1},
	"share.create":    {2, 2},
	"share.list":      {1, 2},
	"share.open":      {1, 1},
	"share.rm":        {1, 1},
	"star.add":        {2, 2},
	"star.list":       {0, 0},
	"star.rm":         {2, 2},
	"skill.install":   {0, 0},
	"trash.clean":     {1, 1},
	"trash.list":      {1, 1},
	"trash.restore":   {2, 2},
	"version.version": {0, 0},
}

// Execute runs one CLI invocation and returns the process exit code.
// Usage errors return 2; every other error returns 1.
func Execute(args []string, out, errOut io.Writer) int {
	inv, err := parseInvocation(args)
	if err != nil {
		return renderError(errOut, err)
	}
	// --version is answered before anything else so it works with no config,
	// no credentials and no network.
	if boolFlag(inv.flags, "version") {
		printVersion(out)
		return 0
	}
	// Reject a bad jq expression before the command runs, so a write never
	// happens and then fails only while rendering its result.
	if expr := inv.flags["jq"]; expr != "" {
		if err := validateJQ(expr); err != nil {
			return renderError(errOut, Usagef("invalid --jq expression: %v", err))
		}
	}
	if boolFlag(inv.flags, "help") {
		return runHelp(out, errOut, inv.pos)
	}
	if len(inv.pos) == 0 {
		printRootHelp(out)
		return 0
	}
	if inv.pos[0] == "schema" {
		return runSchema(out, errOut, inv.pos[1:], inv.flags)
	}

	cmd, cmdArgs, ok := resolveCommand(inv.pos)
	if !ok {
		if len(inv.pos) == 1 && hasDomain(inv.pos[0]) {
			printDomainHelp(out, inv.pos[0])
			return 0
		}
		if len(inv.pos) == 1 {
			return renderError(errOut, Usagef("unknown command %q", inv.pos[0]))
		}
		return renderError(errOut, Usagef("unknown command %q", strings.Join(inv.pos[:2], " ")))
	}
	// The version command needs no settings or client either; answer it before
	// the config file is read.
	if cmd.Domain == "version" {
		if len(cmdArgs) != 0 {
			return renderError(errOut, Usagef("usage: seafile-cli %s", cmd.Usage))
		}
		printVersion(out)
		return 0
	}
	applyDefaults(cmd, inv.flags)
	for _, f := range cmd.Flags {
		if f.Required && inv.flags[f.Name] == "" {
			return renderError(errOut, Usagef("missing required flag --%s", f.Name))
		}
	}
	if spec, ok := commandArgs[cmd.Domain+"."+cmd.Name]; ok {
		if len(cmdArgs) < spec.min || len(cmdArgs) > spec.max {
			return renderError(errOut, Usagef("usage: seafile-cli %s", cmd.Usage))
		}
		for _, arg := range cmdArgs[:spec.min] {
			if arg == "" {
				return renderError(errOut, Usagef("usage: seafile-cli %s", cmd.Usage))
			}
		}
	}
	if !boolFlag(inv.flags, "dry-run") && effectiveRisk(cmd) == RiskHighWrite && !boolFlag(inv.flags, "yes") {
		return renderError(errOut, Usagef("%s; pass --yes to confirm", describeHighRisk(cmd, cmdArgs, inv.flags)))
	}

	var settings resolvedSettings
	if !(cmd.Domain == "auth" && cmd.Name == "logout") {
		settings, err = resolveSettings(inv.flags)
		if err != nil {
			return renderError(errOut, err)
		}
	}

	var client api.API
	if needsClient(cmd) {
		if settings.Server == "" {
			return renderError(errOut, errors.New("no server configured: pass --server, set SEAFILE_SERVER, or run 'seafile-cli auth login'"))
		}
		if settings.Token == "" {
			return renderError(errOut, errors.New("no token configured: pass --token, set SEAFILE_TOKEN, or run 'seafile-cli auth login'"))
		}
		// A token saved in the config file is bound to the server saved next
		// to it: never send it to a different server. auth login/logout are
		// exempt because they build their own client from explicit credentials
		// (or only touch the config file) and never send the saved token.
		if settings.TokenFromConfig && !sameServer(settings.Server, settings.Config.Server) {
			return renderError(errOut, fmt.Errorf("保存的 token 属于 %s，要访问 %s 请用 --token 或 SEAFILE_TOKEN", settings.Config.Server, settings.Server))
		}
		client = newAPIClient(api.Options{
			Server:    settings.Server,
			Token:     settings.Token,
			DryRun:    boolFlag(inv.flags, "dry-run"),
			Verbose:   boolFlag(inv.flags, "verbose"),
			UserAgent: userAgent(),
			Log:       errOut,
		})
		if boolFlag(inv.flags, "dry-run") {
			client = dryRunAPI{API: client}
		}
	}

	c := &Context{
		Cmd:    cmd,
		Args:   cmdArgs,
		Flags:  inv.flags,
		API:    client,
		Server: settings.Server,
		Token:  settings.Token,
		JSON:   boolFlag(inv.flags, "json") || inv.flags["jq"] != "",
		JQ:     inv.flags["jq"],
		DryRun: boolFlag(inv.flags, "dry-run"),
		Yes:    boolFlag(inv.flags, "yes"),
		Out:    out,
		Err:    errOut,
	}
	if err := cmd.Run(c); err != nil {
		return renderError(errOut, err)
	}
	return 0
}

// parseInvocation walks args once. Global flags and the current command's flags
// are accepted before or after the subcommand; "--" ends flag parsing.
func parseInvocation(args []string) (*invocation, error) {
	inv := &invocation{flags: make(map[string]string, len(globalFlags))}
	for _, f := range globalFlags {
		if f.Type == FlagBool {
			inv.flags[f.Name] = "false"
		} else {
			inv.flags[f.Name] = f.Default
		}
	}
	afterDashes := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if afterDashes {
			inv.pos = append(inv.pos, arg)
			inv.cmd = provisionalCommand(inv.pos)
			continue
		}
		if arg == "--" {
			afterDashes = true
			continue
		}
		if !isFlagToken(arg) {
			inv.pos = append(inv.pos, arg)
			inv.cmd = provisionalCommand(inv.pos)
			continue
		}
		name, value, hasValue := splitFlag(arg)
		def, ok := lookupFlag(inv.cmd, name)
		if !ok {
			return nil, Usagef("unknown flag: %s", flagTokenName(arg))
		}
		if def.Type == FlagBool {
			if hasValue {
				canonical, valid := parseBoolValue(value)
				if !valid {
					return nil, Usagef("invalid value %q for flag --%s: want true or false", value, def.Name)
				}
				inv.flags[def.Name] = canonical
			} else {
				inv.flags[def.Name] = "true"
			}
			continue
		}
		if !hasValue {
			i++
			if i >= len(args) {
				return nil, Usagef("flag --%s needs a value", def.Name)
			}
			value = args[i]
		}
		if def.Type == FlagInt && !isDigits(value) {
			return nil, Usagef("invalid value %q for flag --%s: want a non-negative integer", value, def.Name)
		}
		inv.flags[def.Name] = value
	}
	return inv, nil
}

func isFlagToken(arg string) bool {
	return len(arg) > 1 && arg[0] == '-' && arg != "-"
}

func parseBoolValue(value string) (canonical string, ok bool) {
	switch strings.ToLower(value) {
	case "true", "1":
		return "true", true
	case "false", "0":
		return "false", true
	}
	return "", false
}

func isDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func splitFlag(arg string) (name, value string, hasValue bool) {
	body := arg[1:]
	if strings.HasPrefix(body, "-") {
		body = body[1:]
	}
	if i := strings.IndexByte(body, '='); i >= 0 {
		return body[:i], body[i+1:], true
	}
	return body, "", false
}

// flagTokenName renders a flag token for errors without echoing its value.
func flagTokenName(arg string) string {
	body := strings.TrimLeft(arg, "-")
	if i := strings.IndexByte(body, '='); i >= 0 {
		body = body[:i]
	}
	if len(body) == 1 {
		return "-" + body
	}
	return "--" + body
}

func lookupFlag(cmd *Command, name string) (Flag, bool) {
	if cmd != nil {
		for _, f := range cmd.Flags {
			if f.Name == name || (len(name) == 1 && f.Short == name) {
				return f, true
			}
		}
	}
	for _, f := range globalFlags {
		if f.Name == name || (len(name) == 1 && f.Short == name) {
			return f, true
		}
	}
	return Flag{}, false
}

// provisionalCommand is the best command guess while flags are still being
// parsed; it lets command flags resolve once the domain/method is known.
func provisionalCommand(pos []string) *Command {
	if len(pos) == 0 {
		return nil
	}
	if cmd, _, ok := resolveCommand(pos); ok {
		return cmd
	}
	return nil
}

// resolveCommand finds the command and its positional arguments.
// It accepts "domain method ...", "domain.method ...", and single-level
// domains such as "search keyword" where the method is the domain itself.
func resolveCommand(pos []string) (*Command, []string, bool) {
	if len(pos) == 0 {
		return nil, nil, false
	}
	if i := strings.IndexByte(pos[0], '.'); i > 0 && i < len(pos[0])-1 {
		if c := findCommand(pos[0][:i], pos[0][i+1:]); c != nil {
			return c, pos[1:], true
		}
	}
	if len(pos) >= 2 {
		if c := findCommand(pos[0], pos[1]); c != nil {
			return c, pos[2:], true
		}
	}
	if c := findCommand(pos[0], pos[0]); c != nil {
		return c, pos[1:], true
	}
	if len(pos) >= 2 {
		if cmds := domainCommands(pos[0]); len(cmds) == 1 {
			return cmds[0], pos[1:], true
		}
	}
	return nil, nil, false
}

func findCommand(domain, name string) *Command {
	for _, c := range registry {
		if c.Domain == domain && c.Name == name {
			return c
		}
	}
	return nil
}

func domainCommands(domain string) []*Command {
	var out []*Command
	for _, c := range registry {
		if c.Domain == domain {
			out = append(out, c)
		}
	}
	return out
}

func hasDomain(domain string) bool {
	return domain == "schema" || len(domainCommands(domain)) > 0
}

func applyDefaults(cmd *Command, flags map[string]string) {
	for _, f := range cmd.Flags {
		if _, ok := flags[f.Name]; ok {
			continue
		}
		if f.Type == FlagBool {
			flags[f.Name] = "false"
		} else {
			flags[f.Name] = f.Default
		}
	}
}

// validateJQ parses and compiles a jq expression, catching both syntax errors
// and expressions the compiler rejects (such as an undefined variable).
func validateJQ(expr string) error {
	q, err := gojq.Parse(expr)
	if err != nil {
		return err
	}
	_, err = gojq.Compile(q)
	return err
}

// effectiveRisk reports the risk declared by the command.
func effectiveRisk(cmd *Command) Risk {
	return cmd.Risk
}

func describeHighRisk(cmd *Command, args []string, flags map[string]string) string {
	switch cmd.Domain + "." + cmd.Name {
	case "repo.remove":
		if len(args) > 0 && args[0] != "" {
			return fmt.Sprintf("would remove repo %q and all of its files", args[0])
		}
		return "would remove a repo and all of its files"
	case "file.rm":
		if len(args) >= 2 {
			if boolFlag(flags, "dir") {
				return fmt.Sprintf("would recursively delete directory %q in repo %q", args[1], args[0])
			}
			return fmt.Sprintf("would delete file %q in repo %q", args[1], args[0])
		}
		if boolFlag(flags, "dir") {
			return "would recursively delete a directory"
		}
		return "would delete a file"
	}
	return fmt.Sprintf("would run high-risk command %q", cmd.Domain+" "+cmd.Name)
}

func boolFlag(flags map[string]string, name string) bool {
	return flags[name] == "true"
}

func renderError(w io.Writer, err error) int {
	var ue *UsageError
	if errors.As(err, &ue) {
		fmt.Fprintf(w, "error: %s\n", ue.Msg)
		return 2
	}
	fmt.Fprintf(w, "error: %v\n", err)
	return 1
}

// needsClient reports whether the command talks to the server directly. The
// login command builds its own client after it knows which credentials to use,
// and skill install only writes a local file.
func needsClient(cmd *Command) bool {
	if cmd.Domain == "skill" {
		return false
	}
	return !(cmd.Domain == "auth" && (cmd.Name == "login" || cmd.Name == "logout"))
}

// dryRunAPI makes previews work in every domain: without a response a repo
// name cannot be resolved, so it falls back to the name itself. The wrapped
// client still prints each request it would send.
type dryRunAPI struct {
	api.API
}

func (d dryRunAPI) ResolveRepo(ctx context.Context, nameOrID string) (*model.Repo, error) {
	repo, err := d.API.ResolveRepo(ctx, nameOrID)
	if err == nil && repo != nil && repo.ID != "" {
		return repo, nil
	}
	return &model.Repo{ID: nameOrID, Name: nameOrID}, nil
}

// repoFor resolves a repo argument. In dry-run mode an unresolvable name falls
// back to the argument itself so the preview still runs without a network call.
func repoFor(c *Context, arg string) (*model.Repo, error) {
	repo, err := c.API.ResolveRepo(context.Background(), arg)
	if c.DryRun {
		if repo == nil {
			repo = &model.Repo{}
		}
		if repo.ID == "" {
			repo.ID = arg
		}
		if repo.Name == "" {
			repo.Name = arg
		}
		return repo, nil
	}
	if err != nil {
		return nil, err
	}
	if repo == nil {
		return nil, fmt.Errorf("resolve repo %q: empty response", arg)
	}
	return repo, nil
}

// --- help ---

func runHelp(out, errOut io.Writer, pos []string) int {
	if len(pos) == 0 {
		printRootHelp(out)
		return 0
	}
	if pos[0] == "schema" {
		printSchemaHelp(out)
		return 0
	}
	if cmd, _, ok := resolveCommand(pos); ok {
		printCommandHelp(out, cmd)
		return 0
	}
	if len(pos) == 1 && hasDomain(pos[0]) {
		printDomainHelp(out, pos[0])
		return 0
	}
	return renderError(errOut, Usagef("unknown command %q", strings.Join(pos, " ")))
}

func orderedDomains() []string {
	seen := make(map[string]bool, len(domainOrder))
	out := make([]string, 0, len(domainOrder))
	for _, d := range domainOrder {
		if len(domainCommands(d)) > 0 {
			out = append(out, d)
			seen[d] = true
		}
	}
	var extra []string
	for _, c := range registry {
		if !seen[c.Domain] {
			extra = append(extra, c.Domain)
			seen[c.Domain] = true
		}
	}
	sort.Strings(extra)
	return append(out, extra...)
}

func sortedDomainCommands(domain string) []*Command {
	cmds := domainCommands(domain)
	sort.Slice(cmds, func(i, j int) bool { return cmds[i].Name < cmds[j].Name })
	return cmds
}

func printRootHelp(w io.Writer) {
	fmt.Fprintln(w, "seafile-cli - command-line client for a self-hosted Seafile server")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  seafile-cli <domain> <method> [arguments] [flags]")
	fmt.Fprintln(w, "  seafile-cli <domain>.<method> [arguments] [flags]")
	fmt.Fprintln(w, "  seafile-cli schema [domain.method]")
	for _, d := range orderedDomains() {
		fmt.Fprintln(w)
		fmt.Fprintf(w, "%s: %s\n", d, domainSummaries[d])
		for _, c := range sortedDomainCommands(d) {
			tag := ""
			if c.Risk == RiskHighWrite {
				tag = " [high-risk-write]"
			}
			fmt.Fprintf(w, "  %-16s %s%s\n", c.Name, c.Summary, tag)
		}
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "schema: show command usage, risk and flags")
	fmt.Fprintf(w, "  %-16s %s\n", "schema [domain.method]", "List every command, or show one command's schema")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global flags:")
	printGlobalFlagTable(w)
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Run 'seafile-cli <domain> --help' for one domain, or 'seafile-cli <domain>.<method> --help' for one command.")
}

func printDomainHelp(w io.Writer, domain string) {
	if domain == "schema" {
		printSchemaHelp(w)
		return
	}
	fmt.Fprintf(w, "seafile-cli %s - %s\n\n", domain, domainSummaries[domain])
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintf(w, "  seafile-cli %s <method> [arguments] [flags]\n\n", domain)
	fmt.Fprintln(w, "Methods:")
	for _, c := range sortedDomainCommands(domain) {
		tag := ""
		if c.Risk == RiskHighWrite {
			tag = " [high-risk-write]"
		}
		fmt.Fprintf(w, "  %-14s %s%s\n", c.Name, c.Summary, tag)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global flags: --server, --token, --config, --json, --jq, --dry-run, --yes, --verbose, -h/--help")
	fmt.Fprintf(w, "Run 'seafile-cli %s.<method> --help' for one command's flags.\n", domain)
}

func printCommandHelp(w io.Writer, c *Command) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintf(w, "  seafile-cli %s\n", c.Usage)
	fmt.Fprintln(w)
	if c.Summary != "" {
		fmt.Fprintln(w, c.Summary)
		fmt.Fprintln(w)
	}
	fmt.Fprintf(w, "Risk: %s\n", c.Risk)
	if c.Domain == "file" && c.Name == "rm" {
		fmt.Fprintln(w, "  (deleting a file or a directory requires --yes)")
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Flags:")
	printFlagTable(w, c)
}

func printGlobalFlagTable(w io.Writer) {
	var rows [][]string
	for _, f := range globalFlags {
		rows = append(rows, flagRow(f, false))
	}
	cli.Table(w, []string{"FLAG", "TYPE", "DEFAULT", "DESCRIPTION"}, rows)
}

func printFlagTable(w io.Writer, c *Command) {
	var rows [][]string
	for _, f := range c.Flags {
		rows = append(rows, flagRow(f, false))
	}
	for _, f := range globalFlags {
		rows = append(rows, flagRow(f, true))
	}
	cli.Table(w, []string{"FLAG", "TYPE", "DEFAULT", "DESCRIPTION"}, rows)
}

func flagRow(f Flag, global bool) []string {
	name := "--" + f.Name
	if f.Short != "" {
		name = "-" + f.Short + ", " + name
	}
	def := f.Default
	if f.Type == FlagBool && def == "" {
		def = "false"
	}
	if def == "" {
		def = "-"
	}
	usage := f.Usage
	if global {
		usage += " (global)"
	}
	if f.Required {
		usage += " (required)"
	}
	return []string{name, flagTypeName(f.Type), def, usage}
}

func flagTypeName(t FlagType) string {
	switch t {
	case FlagBool:
		return "bool"
	case FlagInt:
		return "int"
	default:
		return "string"
	}
}

// --- schema ---

type schemaFlag struct {
	Name     string `json:"name"`
	Short    string `json:"short,omitempty"`
	Type     string `json:"type"`
	Default  string `json:"default,omitempty"`
	Usage    string `json:"usage"`
	Required bool   `json:"required,omitempty"`
	Global   bool   `json:"global,omitempty"`
}

type schemaEntry struct {
	Command string       `json:"command"`
	Usage   string       `json:"usage"`
	Summary string       `json:"summary"`
	Risk    string       `json:"risk"`
	Notes   string       `json:"notes,omitempty"`
	Flags   []schemaFlag `json:"flags"`
}

func runSchema(out, errOut io.Writer, args []string, flags map[string]string) int {
	jsonMode := boolFlag(flags, "json") || flags["jq"] != ""
	if len(args) > 2 {
		return renderError(errOut, Usagef("usage: seafile-cli schema [domain.method]"))
	}
	if len(args) == 0 {
		entries := allSchemaEntries()
		if jsonMode {
			if err := cli.Emit(out, true, flags["jq"], entries, nil, nil); err != nil {
				return renderError(errOut, err)
			}
			return 0
		}
		rows := make([][]string, 0, len(entries))
		for _, e := range entries {
			rows = append(rows, []string{e.Command, e.Risk, e.Summary})
		}
		cli.Table(out, []string{"COMMAND", "RISK", "SUMMARY"}, rows)
		return 0
	}
	target := strings.Join(args, ".")
	parts := strings.SplitN(target, ".", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return renderError(errOut, Usagef("invalid command name %q: want domain.method", target))
	}
	cmd := findCommand(parts[0], parts[1])
	if cmd == nil {
		return renderError(errOut, Usagef("unknown command %q", target))
	}
	entry := schemaEntryFor(cmd)
	if jsonMode {
		if err := cli.Emit(out, true, flags["jq"], entry, nil, nil); err != nil {
			return renderError(errOut, err)
		}
		return 0
	}
	printSchemaDetail(out, entry)
	return 0
}

func allSchemaEntries() []schemaEntry {
	var entries []schemaEntry
	for _, d := range orderedDomains() {
		for _, c := range sortedDomainCommands(d) {
			entries = append(entries, schemaEntryFor(c))
		}
	}
	entries = append(entries, schemaEntry{
		Command: "schema",
		Usage:   "seafile-cli schema [domain.method]",
		Summary: domainSummaries["schema"],
		Risk:    RiskRead.String(),
	})
	return entries
}

func schemaEntryFor(c *Command) schemaEntry {
	e := schemaEntry{
		Command: c.Domain + "." + c.Name,
		Usage:   "seafile-cli " + c.Usage,
		Summary: c.Summary,
		Risk:    c.Risk.String(),
	}
	if c.Domain == "file" && c.Name == "rm" {
		e.Notes = "high-risk-write: deleting a file or a directory requires --yes"
	}
	for _, f := range c.Flags {
		e.Flags = append(e.Flags, schemaFlag{
			Name:     f.Name,
			Short:    f.Short,
			Type:     flagTypeName(f.Type),
			Default:  schemaDefault(f),
			Usage:    f.Usage,
			Required: f.Required,
		})
	}
	for _, f := range globalFlags {
		e.Flags = append(e.Flags, schemaFlag{
			Name:     f.Name,
			Short:    f.Short,
			Type:     flagTypeName(f.Type),
			Default:  schemaDefault(f),
			Usage:    f.Usage,
			Required: f.Required,
			Global:   true,
		})
	}
	return e
}

func schemaDefault(f Flag) string {
	if f.Type == FlagBool && f.Default == "" {
		return "false"
	}
	return f.Default
}

func printSchemaDetail(w io.Writer, e schemaEntry) {
	fmt.Fprintf(w, "command: %s\n", e.Command)
	fmt.Fprintf(w, "usage: %s\n", e.Usage)
	fmt.Fprintf(w, "summary: %s\n", e.Summary)
	fmt.Fprintf(w, "risk: %s\n", e.Risk)
	if e.Notes != "" {
		fmt.Fprintf(w, "note: %s\n", e.Notes)
	}
	fmt.Fprintln(w)
	fmt.Fprintln(w, "flags:")
	rows := make([][]string, 0, len(e.Flags))
	for _, f := range e.Flags {
		name := "--" + f.Name
		if f.Short != "" {
			name = "-" + f.Short + ", " + name
		}
		def := f.Default
		if def == "" {
			def = "-"
		}
		usage := f.Usage
		if f.Global {
			usage += " (global)"
		}
		if f.Required {
			usage += " (required)"
		}
		rows = append(rows, []string{name, f.Type, def, usage})
	}
	cli.Table(w, []string{"FLAG", "TYPE", "DEFAULT", "DESCRIPTION"}, rows)
}

func printSchemaHelp(w io.Writer) {
	fmt.Fprintln(w, "seafile-cli schema - show command usage, risk and flags")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  seafile-cli schema                List every command")
	fmt.Fprintln(w, "  seafile-cli schema domain.method  Show one command's usage, risk and flags")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Use --json or --jq for machine-readable output.")
}

// --- settings ---

type resolvedSettings struct {
	Server          string
	Token           string
	TokenFromConfig bool
	ConfigPath      string
	Config          config
}

// resolveSettings applies the documented precedence: flags, then environment,
// then the config file. A token given as "-" is read from stdin exactly once.
func resolveSettings(flags map[string]string) (resolvedSettings, error) {
	path, err := configFilePath(flags["config"])
	if err != nil {
		return resolvedSettings{}, err
	}
	cfg, err := loadConfig(path)
	if err != nil {
		return resolvedSettings{}, err
	}
	s := resolvedSettings{ConfigPath: path, Config: cfg}
	switch {
	case strings.TrimSpace(flags["server"]) != "":
		s.Server = strings.TrimSpace(flags["server"])
	case strings.TrimSpace(os.Getenv("SEAFILE_SERVER")) != "":
		s.Server = strings.TrimSpace(os.Getenv("SEAFILE_SERVER"))
	default:
		s.Server = cfg.Server
	}
	switch {
	case flags["token"] == "-":
		token, err := readStdinToken()
		if err != nil {
			return resolvedSettings{}, err
		}
		s.Token = token
	case strings.TrimSpace(flags["token"]) != "":
		s.Token = strings.TrimSpace(flags["token"])
	case strings.TrimSpace(os.Getenv("SEAFILE_TOKEN")) != "":
		s.Token = strings.TrimSpace(os.Getenv("SEAFILE_TOKEN"))
	default:
		s.Token = cfg.Token
		s.TokenFromConfig = cfg.Token != ""
	}
	s.Server = normalizeServer(s.Server)
	return s, nil
}

func readStdinToken() (string, error) {
	line, err := bufio.NewReader(stdinReader).ReadString('\n')
	if err != nil && line == "" {
		if errors.Is(err, io.EOF) {
			return "", Usagef("no token on stdin")
		}
		return "", fmt.Errorf("read token from stdin: %w", err)
	}
	token := strings.TrimSpace(line)
	if token == "" {
		return "", Usagef("no token on stdin")
	}
	return token, nil
}

func normalizeServer(server string) string {
	server = strings.TrimSpace(server)
	if server == "" {
		return ""
	}
	server = strings.TrimRight(server, "/")
	if !strings.Contains(server, "://") {
		server = "http://" + server
	}
	return server
}

// sameServer reports whether two server URLs address the same server. Trailing
// slashes are ignored and the scheme and host compare case-insensitively; the
// path still has to match.
func sameServer(a, b string) bool {
	a, b = normalizeServer(a), normalizeServer(b)
	if a == "" || b == "" {
		return a == b
	}
	ua, err := url.Parse(a)
	if err != nil {
		return false
	}
	ub, err := url.Parse(b)
	if err != nil {
		return false
	}
	return strings.EqualFold(ua.Scheme, ub.Scheme) &&
		strings.EqualFold(ua.Host, ub.Host) &&
		ua.EscapedPath() == ub.EscapedPath()
}
