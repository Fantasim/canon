package main

import "github.com/fantasim/canonlang/internal/testkit/progen"

// call is one captured test call: its receiver (an index into probe.heals, unused for a free
// function), its two arguments and the value the probed function returns.
type call struct {
	recv int
	a, b int64
	want int64
}

// probe is the whole model: the receivers' heal values and the captured calls in call order.
type probe struct {
	heals []int64
	calls []call
}

// price is the probed function: min(heal + a*3 + b, resultCap). No input of a call overflows.
func price(heal, a, b int64) int64 {
	return min(heal+a*factor+b, resultCap)
}

// span draws a value of -bound..bound.
func span(r *progen.Rand, bound int) int64 {
	return int64(r.Intn(bound*both+1) - bound)
}

// newProbe is the n calls of seed over recv receivers (none: a free function), call i going to
// receiver i mod recv. The generator is progen's splitmix64 of the seed, never the clock.
func newProbe(seed uint64, n, recv int) probe {
	r := progen.NewRand(seed)
	p := probe{heals: make([]int64, recv), calls: make([]call, n)}
	for i := range p.heals {
		p.heals[i] = 1 + int64(r.Intn(healBound))
	}
	for i := range p.calls {
		c := call{a: span(r, argBound), b: span(r, argBound)}
		var heal int64
		if recv > 0 {
			c.recv = i % recv
			heal = p.heals[c.recv]
		}
		c.want = price(heal, c.a, c.b)
		p.calls[i] = c
	}
	return p
}
