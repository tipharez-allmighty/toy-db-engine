// Package btree
package btree

import (
	"errors"
	"fmt"
	"os"
)

const pageSize = 4096

var errPageNotFound = errors.New("page not found")

// pageID is uint32 because
// it gives 16 TB per file, postgres uses uint32 as well
// 8 + 4 = 12 bytes per entry, about 341 children per page
type pageID uint32

type pager struct {
	file      *os.File
	pageCount uint32
}

func (p *pager) getOffset(id pageID) int64 {
	return int64(id) * pageSize
}

func (p *pager) close() error {
	return p.file.Close()
}

func (p *pager) sync() error {
	return p.file.Sync()
}

func (p *pager) allocate() (pageID, error) {
	buf := make([]byte, pageSize)
	id := pageID(p.pageCount)
	_, err := p.file.WriteAt(buf, p.getOffset(id))
	if err != nil {
		return id, fmt.Errorf("failed to allocate new page at pageID %v: %w", id, err)
	}
	p.pageCount++
	return id, nil
}

func (p *pager) readPage(id pageID) ([]byte, error) {
	if uint32(id) >= p.pageCount {
		return nil, fmt.Errorf("failed to find page at pageID %v: %w", id, errPageNotFound)
	}
	buf := make([]byte, pageSize)
	_, err := p.file.ReadAt(buf, p.getOffset(id))
	if err != nil {
		return nil, fmt.Errorf("failed to read page at pageID %v: %w", id, err)
	}
	return buf, nil
}

func (p *pager) writePage(id pageID, data []byte) error {
	if uint32(id) >= p.pageCount {
		return fmt.Errorf("failed to find page at pageID %v: %w", id, errPageNotFound)
	}
	if len(data) != pageSize {
		return fmt.Errorf("write page length %v with pageID %v, want %v", len(data), id, pageSize)
	}
	_, err := p.file.WriteAt(data, p.getOffset(id))
	if err != nil {
		return fmt.Errorf("failed to write pageID %v: %w", id, err)
	}
	return nil
}

func openPager(path string) (*pager, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("failed to open a file %v: %w", path, err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("failed to get stats of the file %v: %w", path, err)
	}
	if info.Size()%pageSize != 0 {
		_ = file.Close()
		return nil, fmt.Errorf("failed to recognize file %v, page size is not multiple of %v", path, pageSize)
	}
	pageCount := uint32(info.Size() / pageSize)
	p := &pager{file, pageCount}
	if p.pageCount == 0 {
		_, err := p.allocate()
		if err != nil {
			_ = file.Close()
			return nil, err
		}
	}
	return p, nil
}
