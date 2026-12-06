package binwire_test

import (
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/fantasim/canonlang/internal/binwire"
)

// BINARY.md §4.10 (BIN-11), TYPES.md §13.2: `u: ref evs | "ea"` holding the ref ea, whose wire is the literal's string, is written as the literal: selector 1, no base (the row is 00 01 after `other`'s ordinal).
func TestUnionRef(t *testing.T) {
	p, v := valueIn(t, analyze(t, membersDir, nil), membersPkg, "h")
	b, err := binwire.Encode(inputOf(t, p, v))
	if err != nil {
		t.Fatal(err)
	}
	h := binary.LittleEndian.Uint32(b[16:])
	row := b[h+4 : h+4+binary.LittleEndian.Uint32(b[h:])]
	if want := []byte{0, 1}; !slices.Equal(row, want) {
		t.Errorf("row %x, want %x", row, want)
	}
}

// BINARY.md §4.11 (BIN-12): a dependent map inside another whose value reads the outer key cannot be placed (ir.Source names no binder): Encode and Limits refuse it with ErrInternal rather than write the inner key's member.
func TestNestedBinder(t *testing.T) {
	p, v := valueIn(t, analyze(t, membersDir, nil), membersPkg, "nested")
	_, err := binwire.Encode(inputOf(t, p, v))
	if !errors.Is(err, binwire.ErrInternal) {
		t.Errorf("Encode: %v, want ErrInternal", err)
	}
	if err := binwire.Limits(p, v); !errors.Is(err, binwire.ErrInternal) {
		t.Errorf("Limits: %v, want ErrInternal", err)
	}
}

// BINARY.md §7 (BIN-25): Limits resolves refs through Package.Entry as Encode does: a discriminant across a ref, a record parameter and a dependent map's key are within the limits.
func TestLimitsResolvesRefs(t *testing.T) {
	pkgs := analyze(t, membersDir, nil)
	for _, name := range []string{"rewards", "bykey", "outers", "h"} {
		p, v := valueIn(t, pkgs, membersPkg, name)
		if err := binwire.Limits(p, v); err != nil {
			t.Errorf("Limits(%s): %v", name, err)
		}
	}
}
