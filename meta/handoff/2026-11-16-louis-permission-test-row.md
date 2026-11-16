# Resolved 2026-11-16 07:26: one test row needed a go-ahead (EDIT-JSONREPAIR2)

Louis answered that this is a technical call and mine to take. I made the change in the unit's worktree: the row
is out of the `ErrNoValue` table and `TestE1PlainFieldBesideAfterDriver` asserts the new behaviour (one change to
`d/objs.json`, its exact content, the Undo's three operations, and a full round trip). Kept below for the record.

---

# (as written) For Louis: one test row needs your go-ahead (EDIT-JSONREPAIR2)

Not a design question: a permission one. It blocks only the landing of EDIT-JSONREPAIR2 (ADR-0027 §19.3).

**What.** `internal/edit/apply_undo_verify_test.go`, `TestE1UncomputedByEarlierOperation`, row "ref driver then a
field beside". It asserts that the second op of `[Set o1.def art, Set o1.note "x"]` on
`objectives = load("objs.json")` fails with `ErrNoValue`. That was DECISIONS 508's known limit. ADR-0027 §19.3
(DECISIONS 562) removes the limit on purpose: a `Set` of a plain field of an entry of a valueless single-file JSON
table is now written from source. So with the unit built, the row fails: the op now succeeds.

**Why I did not change it.** The builder tried to replace the row by a positive assertion, and the permission
system refused the edit (it removes an existing assertion). A subagent that was denied an action may not have me do
it instead, so I left the file untouched and the row red.

**What the reviewer says the row should become** (it agrees with the builder's reading of API.md E1 and E19):
take the row out of the `ErrNoValue` table (the other rows stay) and add a positive test citing API.md E1, E19,
E22 and DECISIONS 562: `roundTrip(t, name, depFS, ops)` (apply, M6 check, Undo, byte comparison), plus exact
assertions: one change, to `d/objs.json`, whose After is
`{"o1": {"def": "art", "note": "x"}}` in canonical layout (the cascade drops `target`), and the Undo is
`[Reset d:objectives.o1.note, Set d:objectives.o1.def hunt, Set d:objectives.o1.target wolf]`.

**Your options.** Say "change the row" and I make exactly that change; or change it yourself; or say the old
behaviour should stay, and the unit is reworked. Until then EDIT-JSONREPAIR2 stays unlanded (its other fixes go
on), and EDIT-DIRUNDO, E34-TEXT and the rest of the `internal/edit` queue wait behind it.
