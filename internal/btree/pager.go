// Package btree
package btree

import (
	"errors"
	"fmt"
	"os"
)

const PageSize = 4096

var ErrPageNotFound = errors.New("page not found")

// PageID is uint32 because
// it gives 16 TB per file, postgres uses uint32 as well
// 8 + 4 = 12 bytes per entry, about 341 children per page
type PageID uint32

type Pager struct {
	file      *os.File
	pageCount uint32
}

func (p *Pager) getOffset(id PageID) int64 {
	return int64(id) * PageSize
}

func (p *Pager) Close() error {
	return p.file.Close()
}

func (p *Pager) Sync() error {
	return p.file.Sync()
}

func (p *Pager) Allocate() (PageID, error) {
	buf := make([]byte, PageSize)
	id := PageID(p.pageCount)
	_, err := p.file.WriteAt(buf, p.getOffset(id))
	if err != nil {
		return id, fmt.Errorf("failed to allocate new page at pageID %v: %w", id, err)
	}
	p.pageCount++
	return id, nil
}

func (p *Pager) ReadPage(id PageID) ([]byte, error) {
	if uint32(id) >= p.pageCount {
		return nil, fmt.Errorf("failed to find page at pageID %v: %w", id, ErrPageNotFound)
	}
	buf := make([]byte, PageSize)
	_, err := p.file.ReadAt(buf, p.getOffset(id))
	if err != nil {
		return nil, fmt.Errorf("failed to read page at pageID %v: %w", id, err)
	}
	return buf, nil
}

func (p *Pager) WritePage(id PageID, data []byte) error {
	if uint32(id) >= p.pageCount {
		return fmt.Errorf("failed to find page at pageID %v: %w", id, ErrPageNotFound)
	}
	if len(data) != PageSize {
		return fmt.Errorf("write page length %v with pageID %v, want %v", len(data), id, PageSize)
	}
	_, err := p.file.WriteAt(data, p.getOffset(id))
	if err != nil {
		return fmt.Errorf("failed to write pageID %v: %w", id, err)
	}
	return nil
}

func OpenPager(path string) (*Pager, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("failed to open a file %v: %w", path, err)
	}

	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("failed to get stats of the file %v: %w", path, err)
	}
	if info.Size()%PageSize != 0 {
		_ = file.Close()
		return nil, fmt.Errorf("failed to recognize file %v, page size is not multiple of %v", path, PageSize)
	}
	pageCount := uint32(info.Size() / PageSize)
	p := &Pager{file, pageCount}
	if p.pageCount == 0 {
		_, err := p.Allocate()
		if err != nil {
			_ = file.Close()
			return nil, err
		}
	}
	return p, nil
}
