package btree

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	magic         uint32 = 0x544F5944 // "TOYD"
	formatVersion uint32 = 1
	// Quarter of full size page considering all metadata and 4 bytes for PageID
	maxRecordSize int = (pageSize-headerSize)/4 - slotSize - cellHeaderSize - 4
)

var (
	ErrWrongMetadata  = errors.New("wrong metadata")
	ErrKeyNotFound    = errors.New("key not found")
	ErrRecordTooLarge = fmt.Errorf("record is larger than %d", maxRecordSize)
)

// Page 0 layout:
//
//	0-3    magic
//	4-7    version
//	8-11   pageSize
//	12-15  root
type meta struct {
	magic    uint32
	version  uint32
	pageSize uint32
	root     pageID
}

func (m meta) encode() []byte {
	buf := make([]byte, pageSize)
	binary.LittleEndian.PutUint32(buf[0:4], m.magic)
	binary.LittleEndian.PutUint32(buf[4:8], m.version)
	binary.LittleEndian.PutUint32(buf[8:12], m.pageSize)
	binary.LittleEndian.PutUint32(buf[12:16], uint32(m.root))
	return buf
}

func decodeMeta(buf []byte) (meta, error) {
	m := binary.LittleEndian.Uint32(buf[0:4])
	if m != magic {
		return meta{}, fmt.Errorf("not a toy db file: %w", ErrWrongMetadata)
	}
	ver := binary.LittleEndian.Uint32(buf[4:8])
	if ver != formatVersion {
		return meta{}, fmt.Errorf("wrong version format, got %v, want %v: %w", ver, formatVersion, ErrWrongMetadata)
	}
	pSize := binary.LittleEndian.Uint32(buf[8:12])
	if pSize != pageSize {
		return meta{}, fmt.Errorf("wrong page size, got %v, want %v: %w", pSize, pageSize, ErrWrongMetadata)
	}
	root := binary.LittleEndian.Uint32(buf[12:16])
	if root == 0 {
		return meta{}, fmt.Errorf("root page is not set, root id can't be 0: %w", ErrWrongMetadata)
	}
	return meta{m, ver, pSize, pageID(root)}, nil
}

type Btree struct {
	pager *pager
	root  pageID
}

func (b *Btree) Close() error {
	syncErr := b.pager.sync()
	closeErr := b.pager.close()
	return errors.Join(syncErr, closeErr)
}

func OpenBtree(path string) (tree *Btree, err error) {
	p, err := openPager(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = p.close()
		}
	}()
	if p.pageCount > 1 {
		data, err := p.readPage(0)
		if err != nil {
			return nil, err
		}
		m, err := decodeMeta(data)
		if err != nil {
			return nil, err
		}
		return &Btree{p, m.root}, nil
	}
	id, err := p.allocate()
	if err != nil {
		return nil, err
	}
	if err := p.writePage(id, newPage().data); err != nil {
		return nil, err
	}
	m := meta{magic, formatVersion, pageSize, id}
	if err := p.writePage(0, m.encode()); err != nil {
		return nil, err
	}
	return &Btree{p, m.root}, nil
}

func (b *Btree) findLeaf(key []byte) (*page, []pageID, error) {
	var path []pageID
	curID := b.root
	for {
		path = append(path, curID)
		data, err := b.pager.readPage(curID)
		if err != nil {
			return nil, nil, err
		}
		p := &page{data}
		if p.getPageType() == 0 {
			return p, path, nil
		}
		curID, err = p.findChild(key)
		if err != nil {
			return nil, nil, err
		}
	}
}

func (b *Btree) Get(key []byte) ([]byte, error) {
	p, _, err := b.findLeaf(key)
	if err != nil {
		return nil, err
	}
	i, found := p.search(key)
	if !found {
		return nil, ErrKeyNotFound
	}
	_, val := p.getCell(i)
	return val, nil
}

func (b *Btree) Put(key, value []byte) error {
	if len(key)+len(value) > maxRecordSize {
		return ErrRecordTooLarge
	}
	p, path, err := b.findLeaf(key)
	if err != nil {
		return err
	}
	// Adding to or spliting leaf node
	leafID := path[len(path)-1]
	path = path[:len(path)-1]
	err = p.insert(key, value)
	if err == nil {
		return b.pager.writePage(leafID, p.data)
	}
	if !errors.Is(err, errPageFull) {
		return err
	}
	right, err := p.split()
	if err != nil {
		return err
	}
	rKey, _ := right.getCell(0)
	cmp := bytes.Compare(key, rKey)
	if cmp < 0 {
		if err := p.insert(key, value); err != nil {
			return err
		}
	} else {
		if err := right.insert(key, value); err != nil {
			return err
		}
	}
	rightID, err := b.pager.allocate()
	if err != nil {
		return err
	}
	if err := b.pager.writePage(rightID, right.data); err != nil {
		return err
	}
	if err := b.pager.writePage(leafID, p.data); err != nil {
		return err
	}
	// Adding to or spliting internal node
	for i := len(path) - 1; i >= 0; i-- {
		intNodeID := path[i]
		data, err := b.pager.readPage(intNodeID)
		if err != nil {
			return err
		}
		intPage := &page{data}
		valPageID := binary.LittleEndian.AppendUint32(nil, uint32(rightID))
		err = intPage.insert(rKey, valPageID)
		if err == nil {
			return b.pager.writePage(intNodeID, intPage.data)
		}
		if !errors.Is(err, errPageFull) {
			return err
		}
		intRight, err := intPage.split()
		if err != nil {
			return err
		}
		intRightKey, _ := intRight.getCell(0)
		cmp := bytes.Compare(rKey, intRightKey)
		if cmp < 0 {
			if err := intPage.insert(rKey, valPageID); err != nil {
				return err
			}
		} else {
			if err := intRight.insert(rKey, valPageID); err != nil {
				return err
			}
		}
		intRightID, err := b.pager.allocate()
		if err != nil {
			return err
		}
		if err := b.pager.writePage(intRightID, intRight.data); err != nil {
			return err
		}
		if err := b.pager.writePage(intNodeID, intPage.data); err != nil {
			return err
		}
		rKey = intRightKey
		rightID = intRightID
	}
	// New page for a root, in case it doesnt exist or all internal nodes are full
	rootPage := newPage()
	rootPage.setPageType(1)
	if err := rootPage.insert([]byte(""), binary.LittleEndian.AppendUint32(nil, uint32(b.root))); err != nil {
		return err
	}
	if err := rootPage.insert(rKey, binary.LittleEndian.AppendUint32(nil, uint32(rightID))); err != nil {
		return err
	}
	rootPageID, err := b.pager.allocate()
	if err != nil {
		return err
	}
	if err := b.pager.writePage(rootPageID, rootPage.data); err != nil {
		return err
	}
	m := meta{magic, formatVersion, pageSize, rootPageID}
	if err := b.pager.writePage(0, m.encode()); err != nil {
		return err
	}
	b.root = rootPageID
	return nil
}
