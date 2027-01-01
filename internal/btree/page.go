package btree

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	cellCountOffset  = 0
	cellStartOffset  = 2
	pageTypeOffset   = 4
	nextPageOffset   = 6
	checkSumOffset   = 10
	lsnOffset        = 14
	prevLeafOffset   = 22
	headerSize       = 26
	slotSize         = 2
	cellHeaderSize   = 4
	pageSize         = 4096
	pageTypeInternal = 1
	pageTypeLeaf     = 2
	pageTypeOverflow = 3
)

var (
	errPageNotFound    = errors.New("page not found")
	errPageFull        = errors.New("page is full")
	errNotInternalNode = errors.New("page is not internal node")
)

// Page layout:
//
// 0-1    cellCount
// 2-3    cellStart
// 4-5    pageType   1 = internal, 2 = leaf, 3 = overflow
// 6-9    nextPage   next leaf or next overflow page, 0 = none
// 10-13  checksum
// 14-21  lsn
// 22-25  prevLeaf   0 = none
// 26-    slots, or a piece of the value in an overflow page
type page struct {
	data []byte
}

func (p *page) getCellStart() uint16 {
	return binary.LittleEndian.Uint16(p.data[cellStartOffset:])
}

func (p *page) setCellStart(n uint16) {
	binary.LittleEndian.PutUint16(p.data[cellStartOffset:], n)
}

func (p *page) getCellCount() uint16 {
	return binary.LittleEndian.Uint16(p.data[cellCountOffset:])
}

func (p *page) setCellCount(n uint16) {
	binary.LittleEndian.PutUint16(p.data[cellCountOffset:], n)
}

func (p *page) getPageType() uint16 {
	return binary.LittleEndian.Uint16(p.data[pageTypeOffset:])
}

func (p *page) setPageType(t uint16) {
	binary.LittleEndian.PutUint16(p.data[pageTypeOffset:], t)
}

func (p *page) getNextPage() pageID {
	return pageID(binary.LittleEndian.Uint32(p.data[nextPageOffset:]))
}

func (p *page) setNextPage(id pageID) {
	binary.LittleEndian.PutUint32(p.data[nextPageOffset:], uint32(id))
}

func (p *page) getCheckSum() uint32 {
	return binary.LittleEndian.Uint32(p.data[checkSumOffset:])
}

func (p *page) setCheckSum(checkSum uint32) {
	binary.LittleEndian.PutUint32(p.data[checkSumOffset:], checkSum)
}

func (p *page) getLSN() uint64 {
	return binary.LittleEndian.Uint64(p.data[lsnOffset:])
}

func (p *page) setLSN(lsn uint64) {
	binary.LittleEndian.PutUint64(p.data[lsnOffset:], lsn)
}

func (p *page) getPrevLeaf() pageID {
	return pageID(binary.LittleEndian.Uint32(p.data[prevLeafOffset:]))
}

func (p *page) setPrevLeaf(id pageID) {
	binary.LittleEndian.PutUint32(p.data[prevLeafOffset:], uint32(id))
}

func (p *page) getFreeSpace() int {
	slotsEnd := headerSize + int(p.getCellCount())*slotSize
	return int(p.getCellStart()) - slotsEnd
}

func (p *page) getMiddle() int {
	half := (pageSize - headerSize - p.getFreeSpaceAfterDefragment()) / 2
	middle, size := 0, 0
	for {
		key, val := p.getCell(middle)
		size += slotSize + cellHeaderSize + len(key) + len(val)
		if size > half {
			return middle
		}
		middle++
	}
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
	copy(buffPage.data[pageTypeOffset:headerSize], p.data[pageTypeOffset:headerSize])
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

func (p *page) split() (*page, error) {
	right := newPage()
	cellCount := int(p.getCellCount())
	middle := p.getMiddle()
	for i := middle; i < cellCount; i++ {
		key, val := p.getCell(i)
		if err := right.insert(key, val); err != nil {
			return nil, err
		}
	}
	p.setCellCount(uint16(middle))
	right.setPageType(p.getPageType())
	if err := p.defragment(); err != nil {
		return nil, err
	}
	return right, nil
}

func (p *page) findChild(key []byte) (pageID, error) {
	if p.getPageType() != pageTypeInternal {
		return 0, errNotInternalNode
	}
	i, found := p.search(key)
	if !found {
		i--
	}
	_, id := p.getCell(i)
	return pageID(binary.LittleEndian.Uint32(id)), nil
}

func newPage() *page {
	data := make([]byte, pageSize)
	p := &page{data}
	p.setCellStart(pageSize)
	return p
}
