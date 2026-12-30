package btree

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	magic         uint32 = 0x544F5944 // "TOYD"
	formatVersion uint32 = 1
)

var (
	ErrWrongMetadata = errors.New("wrong metadata")
	ErrKeyNotFound   = errors.New("key not found")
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
	data, err := b.pager.readPage(b.root)
	if err != nil {
		return err
	}
	p := &page{data}
	if err := p.insert(key, value); err != nil {
		return err
	}
	return b.pager.writePage(b.root, p.data)
}
