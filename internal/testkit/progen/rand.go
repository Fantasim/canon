package progen

import "github.com/fantasim/canonlang/internal/testkit/rng"

// Rand is the source a case draws from: a case replays from its seed alone.
type Rand = rng.Rand

// NewRand is the source of the case numbered seed.
func NewRand(seed uint64) *Rand { return rng.New(seed) }

// Pick is an element of xs chosen by r; the zero value for an empty xs.
func Pick[T any](r *Rand, xs []T) T { return rng.Pick(r, xs) }
