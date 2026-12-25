package btree

import "encoding/binary"

const (
	headerSize = 4
	slotSize   = 2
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

func newPage() *page {
	data := make([]byte, pageSize)
	p := &page{data}
	p.setCellStart(pageSize)
	return p
}
