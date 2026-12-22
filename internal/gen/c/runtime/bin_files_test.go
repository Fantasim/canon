package cruntime

import (
	"encoding/binary"
	"encoding/hex"
	"hash/crc32"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Where a file's head holds what these tests change (BINARY.md §5.1), the golden they read, and how a file is written to the driver.
const (
	fileCase       = "file" + tab
	needCase       = "need" + tab
	vectorsDir     = "../../../binwire/testdata/vectors"
	statusesFile   = "vec.statuses.cbin"
	statusesReader = 3
	headSizeAt     = 16
	rowCountAt     = 20
	schemaLenAt    = 24
	schemaTextAt   = 26
	statusesDirAt  = 0x30
	headCrcBytes   = 8
	cbinSuffix     = ".cbin"
)

// fileLine is Open's verdict on b by reader number reader, its label, the length it is given (0: b's own) and its own schema.
func fileLine(label string, reader int, claimed uint64, schema string, b []byte) string {
	return fileCase + strings.Join([]string{label, strconv.Itoa(reader), strconv.FormatUint(claimed, 10), schema, hex.EncodeToString(b)}, tab)
}

// schemaOf is the schema identifier of a file's head.
func schemaOf(b []byte) string {
	return string(b[schemaTextAt : schemaTextAt+int(binary.LittleEndian.Uint16(b[schemaLenAt:]))])
}

// editedStatuses is the line of Vector 4 with its head edited and sealed again, read under its own schema.
func editedStatuses(t *testing.T, edit func(b []byte)) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(vectorsDir, statusesFile))
	if err != nil {
		t.Fatal(err)
	}
	schema, end := schemaOf(b), binary.LittleEndian.Uint32(b[headSizeAt:])-headCrcBytes
	edit(b)
	binary.LittleEndian.PutUint32(b[end:], crc32.Checksum(b[:end], castagnoli))
	return fileLine("statuses"+cbinSuffix, statusesReader, 0, schema, b)
}
