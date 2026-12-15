package main

import "errors"

var (
	errArgs       = errors.New("unexpected arguments")
	errNoOut      = errors.New("-out is required")
	errOutDirty   = errors.New("-out must not already exist and hold files")
	errBadRows    = errors.New("-rows must be a positive number of rows")
	errBadVariant = errors.New("-variant must be full, types, typesbin or typesjson")
	errWrite      = errors.New("cannot write the bench project")
)
