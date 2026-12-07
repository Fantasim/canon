package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/fantasim/canonlang/internal/writelock"
)

// Env is the process as a command sees it: its output streams and current directory.
type Env struct {
	Stdin    io.Reader // read by canon edit without a request file and by canon lsp; nil is empty
	Stdout   io.Writer
	Stderr   io.Writer
	Dir      string
	NoColor  bool // NO_COLOR is set and not empty, read by the caller (CLI.md §2.3)
	Terminal bool // Stdout is a terminal, found by the caller
}

// command is one command of CLI.md §3: its own flags, then its run.
type command struct {
	flags func(fs *flag.FlagSet, o *options)
	run   func(inv *invocation) int
}

// commands are the commands this compiler implements, by name.
func commands() map[string]command {
	return map[string]command{
		cmdBuild:   {flags: buildFlags, run: runBuild},
		cmdCheck:   {flags: checkFlags, run: runCheck},
		cmdDecode:  {run: runDecode},
		cmdEdit:    {flags: editFlags, run: runEdit},
		cmdExplain: {flags: explainFlags, run: runExplain},
		cmdFmt:     {flags: fmtFlags, run: runFmt},
		cmdGraph:   {run: runGraph},
		cmdGuide:   {run: runGuide},
		cmdInit:    {flags: initFlags, run: runInit},
		cmdLint:    {flags: lintFlags, run: runLint},
		cmdLock:    {run: runLock},
		cmdLSP:     {run: runLSP},
		cmdNew:     {run: runNew},
		cmdRefs:    {run: runRefs},
		cmdRename:  {flags: renameFlags, run: runRename},
		cmdTest:    {flags: testFlags, run: runTest},
		cmdVersion: {run: runVersion},
	}
}

// invocation is one command being run.
type invocation struct {
	ctx  context.Context
	env  Env
	opt  *options
	args []string
}

// Main runs a command line, without the program name, and returns its exit code (CLI.md §2.5).
func Main(ctx context.Context, args []string, env Env) int {
	o := newOptions()
	global := newFlagSet(o, nil)
	if err := global.Parse(args); err != nil {
		return usageError(env, global, err)
	}
	if global.NArg() == 0 {
		return usageError(env, global, errNoCommand)
	}
	name, rest := global.Arg(0), global.Args()[1:]
	if name == cmdHelp {
		return helpOut(env, global)
	}
	cmd, ok := commands()[name]
	if !ok {
		return usageError(env, global, fmt.Errorf(fmtQuoted, name, errUnknownCommand))
	}
	fs := newFlagSet(o, cmd.flags)
	positional, err := parseInterspersed(fs, rest)
	if err != nil {
		return usageError(env, fs, err)
	}
	if err := o.check(); err != nil {
		return usageError(env, fs, err)
	}
	inv := &invocation{ctx: writelock.WithWaiting(ctx, waitNote(env)), env: env, opt: o, args: positional}
	code := cmd.run(inv)
	if ctx.Err() != nil {
		return inv.fail(ctx.Err())
	}
	return code
}

// waitNote says on standard error whom a writer waits for, once per wait (DECISIONS 352).
func waitNote(env Env) func(writelock.Wait) {
	return func(w writelock.Wait) {
		if w.Holder == "" {
			writeLine(env.Stderr, msgPrefix+fmt.Sprintf(fmtWaitingUnknown, w.Package))
			return
		}
		writeLine(env.Stderr, msgPrefix+fmt.Sprintf(fmtWaiting, w.Package, w.Holder))
	}
}

// parseInterspersed parses flags anywhere among the arguments; after "--" all are arguments.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, fmt.Errorf(fmtWrap, err)
		}
		rest := fs.Args()
		consumed := len(args) - len(rest)
		if len(rest) == 0 || consumed > 0 && args[consumed-1] == endOfFlags {
			return append(positional, rest...), nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

// usageError writes err and the usage to stderr (exit 2).
// A request for help (-h, --help, the help command) is not an error: DECISIONS 322.
func usageError(env Env, fs *flag.FlagSet, err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return helpOut(env, fs)
	}
	writeLine(env.Stderr, msgPrefix+err.Error())
	return printUsage(env.Stderr, fs, exitUsage)
}

// helpOut prints the usage to stdout and exits 0 (DECISIONS 322).
func helpOut(env Env, fs *flag.FlagSet) int {
	printUsage(env.Stdout, fs, exitOK)
	writeLine(env.Stdout, guidePointer)
	return exitOK
}

func printUsage(w io.Writer, fs *flag.FlagSet, code int) int {
	_, _ = io.WriteString(w, usageText)
	fs.SetOutput(w)
	fs.PrintDefaults()
	fs.SetOutput(io.Discard)
	return code
}

func writeLine(w io.Writer, s string) {
	_, _ = io.WriteString(w, s+lineBreak)
}

// abs is dir under the current directory unless absolute; "" is the current directory.
func (inv *invocation) abs(dir string) string {
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return filepath.Join(inv.env.Dir, dir)
}
