package ppc

import (
	"testing"
)

// The bytes of the test data: each load below says what a big-endian processor reads of them.
func testBytes() []byte { return []byte{0x80, 0x01, 0x02, 0x83, 0x04, 0x05, 0x06, 0x07, 0x88, 0x09} }

// atData puts testData in r3 and more in r4.
func atData(more uint32) map[int]uint32 { return map[int]uint32{3: testData, 4: more} }

// Loads and stores of each width, the forms that update rA, the indexed and byte-reversed ones, misaligned addresses
// and the multiple forms.
func TestLoadsAndStores(t *testing.T) {
	d := func(op, rd, ra uint32, off int) []uint32 { return one(dform(op, rd, ra, off)) }
	x := func(ext, rd uint32) []uint32 { return one(xForm{opX, rd, 3, 4, ext, 0}.word()) }
	cases := []struct {
		name string
		set  map[int]uint32
		code []uint32
		regs map[int]uint32
		data []byte
	}{
		{"lwz", atData(0), d(opLwz, 5, 3, 0), r5(0x80010283), nil},
		{"lwz misaligned", atData(0), d(opLwz, 5, 3, 1), r5(0x01028304), nil},
		{"lbz", atData(0), d(opLbz, 5, 3, 0), r5(0x80), nil},
		{"lhz", atData(0), d(opLhz, 5, 3, 0), r5(0x8001), nil},
		{"lha extends the sign", atData(0), d(opLha, 5, 3, 0), r5(0xffff8001), nil},
		{"lwzu updates rA", atData(0), d(opLwzu, 5, 3, 4), map[int]uint32{5: 0x04050607, 3: testData + 4}, nil},
		{"lbzu", atData(0), d(opLbzu, 5, 3, 3), map[int]uint32{5: 0x83, 3: testData + 3}, nil},
		{"lhzu", atData(0), d(opLhzu, 5, 3, 2), map[int]uint32{5: 0x0283, 3: testData + 2}, nil},
		{"lhau", atData(0), d(opLhau, 5, 3, 8), map[int]uint32{5: 0xffff8809, 3: testData + 8}, nil},
		{"lwzx", atData(1), x(xLwzx, 5), r5(0x01028304), nil},
		{"lwzux", atData(4), x(xLwzux, 5), map[int]uint32{5: 0x04050607, 3: testData + 4}, nil},
		{"lbzx", atData(3), x(xLbzx, 5), r5(0x83), nil},
		{"lbzux", atData(3), x(xLbzux, 5), map[int]uint32{5: 0x83, 3: testData + 3}, nil},
		{"lhzx", atData(2), x(xLhzx, 5), r5(0x0283), nil},
		{"lhzux", atData(2), x(xLhzux, 5), map[int]uint32{5: 0x0283, 3: testData + 2}, nil},
		{"lhax", atData(8), x(xLhax, 5), r5(0xffff8809), nil},
		{"lhaux", atData(8), x(xLhaux, 5), map[int]uint32{5: 0xffff8809, 3: testData + 8}, nil},
		{"lwbrx reverses", atData(0), x(xLwbrx, 5), r5(0x83020180), nil},
		{"lhbrx reverses", atData(0), x(xLhbrx, 5), r5(0x0180), nil},
		{"lmw", atData(0), d(opLmw, 30, 3, 0), map[int]uint32{30: 0x80010283, 31: 0x04050607}, nil},
		{"stw", atData(0x11223344), d(opStw, 4, 3, 1), nil, []byte{0x80, 0x11, 0x22, 0x33, 0x44, 0x05}},
		{"stb keeps the low byte", atData(0x11223344), d(opStb, 4, 3, 0), nil, []byte{0x44, 0x01}},
		{"sth", atData(0x11223344), d(opSth, 4, 3, 0), nil, []byte{0x33, 0x44, 0x02}},
		{"stwu", atData(1), d(opStwu, 4, 3, 4), map[int]uint32{3: testData + 4}, []byte{0x80, 0x01, 0x02, 0x83, 0, 0, 0, 1}},
		{"stbu", atData(1), d(opStbu, 4, 3, 1), map[int]uint32{3: testData + 1}, []byte{0x80, 0x01}},
		{"sthu", atData(0xbeef), d(opSthu, 4, 3, 2), map[int]uint32{3: testData + 2}, []byte{0x80, 0x01, 0xbe, 0xef}},
		{"stwx", map[int]uint32{3: testData, 4: 0, 5: 0xdeadbeef}, x(xStwx, 5), nil, []byte{0xde, 0xad, 0xbe, 0xef}},
		{"stwux", map[int]uint32{3: testData, 4: 4, 5: 9}, x(xStwux, 5), map[int]uint32{3: testData + 4}, []byte{0x80, 0x01, 0x02, 0x83, 0, 0, 0, 9}},
		{"stbx", map[int]uint32{3: testData, 4: 1, 5: 0x1ff}, x(xStbx, 5), nil, []byte{0x80, 0xff, 0x02}},
		{"stbux", map[int]uint32{3: testData, 4: 1, 5: 2}, x(xStbux, 5), map[int]uint32{3: testData + 1}, []byte{0x80, 0x02}},
		{"sthx", map[int]uint32{3: testData, 4: 2, 5: 0xcafe}, x(xSthx, 5), nil, []byte{0x80, 0x01, 0xca, 0xfe}},
		{"sthux", map[int]uint32{3: testData, 4: 2, 5: 0xcafe}, x(xSthux, 5), map[int]uint32{3: testData + 2}, []byte{0x80, 0x01, 0xca, 0xfe}},
		{"stwbrx", map[int]uint32{3: testData, 4: 0, 5: 0x11223344}, x(xStwbrx, 5), nil, []byte{0x44, 0x33, 0x22, 0x11}},
		{"sthbrx", map[int]uint32{3: testData, 4: 0, 5: 0x1122}, x(xSthbrx, 5), nil, []byte{0x22, 0x11, 0x02}},
		{"stmw", map[int]uint32{3: testData, 30: 1, 31: 2}, d(opStmw, 30, 3, 0), nil, []byte{0, 0, 0, 1, 0, 0, 0, 2, 0x88}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := ran(t, c.set, testBytes(), c.code...)
			if err != nil {
				t.Fatal(err)
			}
			for r, want := range c.regs { //canon:unordered each register is compared alone
				if m.r[r] != want {
					t.Errorf("r%d = %#x, want %#x", r, m.r[r], want)
				}
			}
			if got := m.access(testData, uint32(len(c.data)), false); string(got) != string(c.data) && c.data != nil {
				t.Errorf("data = %x, want %x", got, c.data)
			}
		})
	}
}
