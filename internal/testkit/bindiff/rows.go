package bindiff

import (
	"encoding/binary"
	"slices"

	"github.com/fantasim/canonlang/internal/binwire"
)

// keyedIn reports a model whose key column has form.
func (m *model) keyedIn(form keyForm) bool {
	return m.sec != nil && m.sec.keyed && m.sec.form == form && len(m.sec.keys) > 0
}

// setWide writes key i of an i64 column as x; setEnum key i of a u32 column; false for another column.
func (m *model) setWide(i int, x uint64) bool {
	if !m.keyedIn(keyWide) {
		return false
	}
	m.sec.keys[i] = binary.LittleEndian.AppendUint64(nil, x)
	return true
}

func (m *model) setEnum(i int, x uint32) bool {
	if !m.keyedIn(keyEnum) {
		return false
	}
	m.sec.keys[i] = binary.LittleEndian.AppendUint32(nil, x)
	return true
}

// rowCountOf is the model's R.
func (m *model) rowCountOf() int { return u32(m.fixed, rowCountAt) }

// dropRow removes the last row of a list, keyed list or table with its key, order entry and retired bit (a coded table one row short of its members: `noRow`, BINARY.md §6.1 step 12).
func dropRow(m *model) bool {
	r := m.rowCountOf()
	if m.fixed[kindAt] == binwire.KindValue || r == 0 || len(m.rows) != r {
		return false
	}
	last := r - 1
	m.rows = m.rows[:last]
	put32(m.fixed, rowCountAt, last)
	if m.sec == nil || !m.sec.keyed {
		return true
	}
	m.sec.keys = m.sec.keys[:last]
	m.sec.order = slices.DeleteFunc(m.sec.order, func(o int) bool { return o == last })
	if m.sec.hasRet {
		m.sec.retired = m.sec.retired[:(last+bitsPerByte-1)/bitsPerByte]
		if last%bitsPerByte != 0 {
			m.sec.retired[last/bitsPerByte] &= byte(1<<(last%bitsPerByte) - 1)
		}
	}
	return true
}

// dupRow repeats a list's last row, one row past a count refinement it met (`elementCount`, §6.1 step 14).
func dupRow(m *model) bool {
	r := m.rowCountOf()
	if m.fixed[kindAt] != binwire.KindList || r == 0 || len(m.rows) != r {
		return false
	}
	m.rows = append(m.rows, slices.Clone(m.rows[r-1]))
	put32(m.fixed, rowCountAt, r+1)
	return true
}
