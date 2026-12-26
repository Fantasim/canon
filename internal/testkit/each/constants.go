package each

// group names the subtest that holds a table's rows: it ends once every row has.
const group = "rows"

// The messages of the failures the helpers report.
const (
	itemFailedFormat = "%s: %v"
	inBuildFormat    = "each.Row in the memo build of %s: its rows are parallel subtests, which wait for a test slot " +
		"that the tests waiting for that build may all hold; use each.All"
)
