package verify

// SetAppliedMemo turns the applied walk memo (DECISIONS 687) on or off, and is what puts it back as it was.
func SetAppliedMemo(on bool) (restore func()) {
	was := appliedOff.Swap(!on)
	return func() { appliedOff.Store(was) }
}
