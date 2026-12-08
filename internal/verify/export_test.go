package verify

// SetAppliedMemo turns the instance walk memo on or off, and is what puts it back as it was.
func SetAppliedMemo(on bool) (restore func()) {
	was := appliedOff.Swap(!on)
	return func() { appliedOff.Store(was) }
}
