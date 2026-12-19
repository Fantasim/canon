package main

const (
	exitOK    = 0
	exitFail  = 1
	exitUsage = 2

	usageText = "usage: envread FILE\n"
	failFmt   = "envread: %v\n"
	nulByte   = "\x00"
)
