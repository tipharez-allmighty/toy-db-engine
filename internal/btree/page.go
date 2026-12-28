package btree

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	headerSize     = 4
	slotSize       = 2
	cellHeaderSize = 4
	pageSize       = 4096
)

var (
	errPageNotFound = errors.New("page not found")
	errPageFull     = errors.New("page is full")
)

// Page layout:
//
//	0-1  cellCount  number of records
//	2-3  cellStart  where the records begin
//	4-   slots, 2 bytes each, in key order
//	...  free space
//	...  records, up to the end of the page
type page struct {
	data []byte
}

func (p *page) getCellStart() uint16 {
	return binary.LittleEndian.Uint16(p.data[2:4])
}

func (p *page) setCellStart(n uint16) {
	binary.LittleEndian.PutUint16(p.data[2:4], n)
}

func (p *page) getCellCount() uint16 {
	return binary.LittleEndian.Uint16(p.data[0:2])
}

func (p *page) setCellCount(n uint16) {
	binary.LittleEndian.PutUint16(p.data[0:2], n)
}

func (p *page) getFreeSpace() int {
	slotsEnd := headerSize + int(p.getCellCount())*slotSize
	return int(p.getCellStart()) - slotsEnd
}

func (p *page) getSlot(i int) uint16 {
	pos := headerSize + i*slotSize
	return binary.LittleEndian.Uint16(p.data[pos : pos+slotSize])
}

func (p *page) setSlot(i int, offset uint16) {
	pos := headerSize + i*slotSize
	binary.LittleEndian.PutUint16(p.data[pos:pos+slotSize], offset)
}

func (p *page) putBytes(data []byte, offset uint16) uint16 {
	return uint16(copy(p.data[offset:], data))
}

func (p *page) getFreeSpaceAfterDefragment() int {
	free := pageSize - headerSize
	for i := range int(p.getCellCount()) {
		key, val := p.getCell(i)
		free -= slotSize + cellHeaderSize + len(key) + len(val)
	}
	return free
}

func (p *page) insert(key, value []byte) error {
	pos, found := p.search(key)
	recordSize := cellHeaderSize + len(key) + len(value)
	spaceNeeded := recordSize
	if !found {
		spaceNeeded += slotSize
	}
	if spaceNeeded > p.getFreeSpace() {
		if spaceNeeded > p.getFreeSpaceAfterDefragment() {
			return errPageFull
		}
		if err := p.defragment(); err != nil {
			return err
		}
	}
	cellStart := p.getCellStart() - uint16(recordSize)
	keyLen := uint16(len(key))
	valueLen := uint16(len(value))
	offset := cellStart
	binary.LittleEndian.PutUint16(p.data[offset:], keyLen)
	offset += 2
	binary.LittleEndian.PutUint16(p.data[offset:], valueLen)
	offset += 2
	offset += p.putBytes(key, offset)
	p.putBytes(value, offset)
	if !found {
		for i := int(p.getCellCount()); i > pos; i-- {
			oldSlotOffset := p.getSlot(i - 1)
			p.setSlot(i, oldSlotOffset)
		}
		p.setCellCount(p.getCellCount() + 1)
	}
	p.setSlot(pos, cellStart)
	p.setCellStart(cellStart)
	return nil
}

func (p *page) delete(key []byte) bool {
	pos, found := p.search(key)
	if !found {
		return false
	}
	cellCount := int(p.getCellCount())
	for i := pos; i < cellCount-1; i++ {
		oldSlotOffset := p.getSlot(i + 1)
		p.setSlot(i, oldSlotOffset)
	}
	p.setCellCount(p.getCellCount() - 1)
	return true
}

func (p *page) getCell(i int) (key, value []byte) {
	cellCount := p.getCellCount()
	if i < 0 || i >= int(cellCount) {
		panic(fmt.Sprintf("cell %v is out of range, page has %v", i, cellCount))
	}
	offset := p.getSlot(i)
	keyLen := binary.LittleEndian.Uint16(p.data[offset : offset+2])
	offset += 2
	valueLen := binary.LittleEndian.Uint16(p.data[offset : offset+2])
	offset += 2
	key = p.data[offset : offset+keyLen]
	offset += keyLen
	value = p.data[offset : offset+valueLen]
	return key, value
}

func (p *page) search(key []byte) (int, bool) {
	cellCount := int(p.getCellCount())
	for i := range cellCount {
		cellKey, _ := p.getCell(i)
		cmp := bytes.Compare(cellKey, key)
		switch {
		case cmp == 0:
			return i, true
		case cmp > 0:
			return i, false
		case cmp < 0:
			continue
		}
	}
	return cellCount, false
}

func (p *page) defragment() error {
	buffPage := newPage()
	cellCount := int(p.getCellCount())
	for i := range cellCount {
		key, val := p.getCell(i)
		if err := buffPage.insert(key, val); err != nil {
			return err
		}
	}
	copy(p.data, buffPage.data)
	return nil
}

func newPage() *page {
	data := make([]byte, pageSize)
	p := &page{data}
	p.setCellStart(pageSize)
	return p
}
