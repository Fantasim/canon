package each

import "errors"

// The ways an item of All fails without returning an error.
var (
	errPanicked = errors.New("each: the item panicked")
	errExited   = errors.New("each: the item ended its goroutine without returning (Fatal, Skip or FailNow)")
)
