package binwire

import (
	"bytes"
	"encoding/binary"

	"github.com/fantasim/canonlang/internal/wire"
)

// Marker is the identifier of a binary data file's generated-file marker (BINARY.md §9, BIN-27): the magic, any version, and at offset 24 a u16 length L from 1 to 486 followed by L bytes matching WIRE.md §8.4's pattern, all within the first 512 bytes, of which it reads no more; ok is false for a file without the marker.
func Marker(b []byte) (schema string, ok bool) {
	b = b[:min(len(b), MarkerBytes)]
	if len(b) < markerFixed || !bytes.Equal(b[:len(Magic)], Magic[:]) {
		return "", false
	}
	n := int(binary.LittleEndian.Uint16(b[schemaAt:]))
	if n < 1 || n > MaxSchemaBytes || markerFixed+n > len(b) {
		return "", false
	}
	s := string(b[markerFixed : markerFixed+n])
	if !wire.SchemaPattern.MatchString(s) {
		return "", false
	}
	return s, true
}
