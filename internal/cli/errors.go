package cli

import "errors"

// Usage errors (CLI.md §2.5, exit 2); each message names its argument before the sentinel.
var (
	errNoCommand      = errors.New("no command given")
	errUnknownCommand = errors.New("unknown command")
	errNoArgs         = errors.New("takes no arguments")
	errLayerConflict  = errors.New("differs from --edit-layer")
	errNotObject      = errors.New("request is not a JSON object")
	errAtMostOneArg   = errors.New("takes at most one argument")
	errTwoArgs        = errors.New("takes exactly two arguments")
	errOneArg         = errors.New("takes exactly one argument")
	errBadRoot        = errors.New("want name=dir")
	errRootTwice      = errors.New("a root is given twice")
	errBadFormat      = errors.New("want --format text or json")
	errBadColor       = errors.New("want --color auto, always or never")
	errBadDecode      = errors.New("want: canon decode <file> [packages...]")
	errLayerDecode    = errors.New("not taken by decode: a layer changes values, never a schema")
	errBadLock        = errors.New("want: canon lock check [packages...]")
	errBadMax         = errors.New("want a count of 0 or more")
	errBadTarget      = errors.New("want go, cpp, c, ts, json, bin, bash, env, view or text")
	errNoRootName     = errors.New("want the name of a consumer root")
	errBadName        = errors.New("not an identifier; give the project name with --name")
	errBadPackage     = errors.New("each segment must be a lowerCamel identifier")
	errExists         = errors.New("already exists")
	errNoContainer    = errors.New("an input field has no container")
	errNoFile         = errors.New("no such file")
	errDenied         = errors.New("permission denied")
	errUnreadable     = errors.New("cannot be read")
	errUnwritable     = errors.New("cannot be written")
	// errChangedMeanwhile is a file another writer changed while canon fmt ran (DECISIONS 352).
	errChangedMeanwhile = errors.New("changed while canon fmt ran; nothing was written, run it again")
	errTooLarge         = errors.New("too large")
	errUnknownTopic     = errors.New("unknown topic; the topics are")
)
