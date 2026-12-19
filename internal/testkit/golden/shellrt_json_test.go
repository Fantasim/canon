package golden

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// jKind is the kind of a JSON value read by the shell round trip's reference.
type jKind uint8

const (
	jNull jKind = iota
	jBool
	jNumber
	jString
	jArray
	jObject
)

// jnode is a JSON value in document order: an object keeps its keys' order, a number its token.
type jnode struct {
	kind  jKind
	text  string   // a number's token, a string's value, a Bool's word
	items []*jnode // an array's elements, an object's values
	keys  []string // an object's keys, parallel to items
}

// errJSONTrailing is parseJSON's error for text after the document.
var errJSONTrailing = errors.New("shell round trip: text after the JSON document")

// parseJSON reads one JSON document, keeping object order and number tokens.
func parseJSON(data []byte) (*jnode, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	n, err := readJSON(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errJSONTrailing
	}
	return n, nil
}

// readJSON reads the next value of dec.
func readJSON(dec *json.Decoder) (*jnode, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := tok.(type) {
	case json.Delim:
		return readContainer(dec, v)
	case json.Number:
		return &jnode{kind: jNumber, text: v.String()}, nil
	case string:
		return &jnode{kind: jString, text: v}, nil
	case bool:
		return &jnode{kind: jBool, text: strconv.FormatBool(v)}, nil
	}
	return &jnode{kind: jNull}, nil
}

// readContainer reads the members of the array or object that d opened, and its closing delimiter.
func readContainer(dec *json.Decoder, d json.Delim) (*jnode, error) {
	n := &jnode{kind: jArray}
	if d == '{' {
		n.kind = jObject
	}
	for dec.More() {
		if n.kind == jObject {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			n.keys = append(n.keys, fmt.Sprint(key))
		}
		item, err := readJSON(dec)
		if err != nil {
			return nil, err
		}
		n.items = append(n.items, item)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	return n, nil
}

// get is the value of an object's key, nil when absent.
func (n *jnode) get(key string) *jnode {
	for i, k := range n.keys {
		if k == key {
			return n.items[i]
		}
	}
	return nil
}

// sameJSON is WIRE.md §5.4's JSON equality for a none marker: the same kind and text, an empty object or array alike.
func sameJSON(a, b *jnode) bool {
	return a.kind == b.kind && a.text == b.text && len(a.items) == len(b.items)
}
