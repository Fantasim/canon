package main

import (
	"fmt"
	"strings"
)

// canonSource is the probe package's one file: the function, its test blocks and the emits.
func canonSource(p probe) []byte {
	var b strings.Builder
	b.WriteString(headText)
	if len(p.heals) == 0 {
		b.WriteString(freeFnText)
		writeFreeBlocks(&b, p.calls)
	} else {
		b.WriteString(recordText)
		writeReceiverBlocks(&b, p)
	}
	b.WriteString(emitText)
	return []byte(b.String())
}

// writeFreeBlocks writes the calls of a free function, callsPerBlock to a `test` block.
func writeFreeBlocks(b *strings.Builder, calls []call) {
	for start := 0; start < len(calls); start += callsPerBlock {
		fmt.Fprintf(b, blockOpenFmt, blockCalls, start/callsPerBlock)
		for _, c := range calls[start:min(start+callsPerBlock, len(calls))] {
			fmt.Fprintf(b, expectFreeFmt, c.a, c.b, c.want)
		}
		b.WriteString(blockClose)
	}
}

// writeReceiverBlocks writes one `test` block per receiver: its record and the calls it takes.
func writeReceiverBlocks(b *strings.Builder, p probe) {
	for i, heal := range p.heals {
		fmt.Fprintf(b, blockOpenFmt, blockReceiver, i)
		fmt.Fprintf(b, letFmt, heal)
		for _, c := range p.calls {
			if c.recv == i {
				fmt.Fprintf(b, expectMethFmt, c.a, c.b, c.want)
			}
		}
		b.WriteString(blockClose)
	}
}
