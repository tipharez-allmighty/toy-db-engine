// Package btree
package btree

import (
	"fmt"
	"os"
)

const PageSize = 4096

// PageID is uint32 because
// it gives 16 TB per file, postgres uses uint32 as well
// 8 + 4 = 12 bytes per entry, about 341 children per page
type PageID uint32

type Pager struct {
	file      *os.File
	pageCount uint32
}

func (p *Pager) Allocate() (PageID, error) {
	buf := make([]byte, PageSize)
	pageID := PageID(p.pageCount)
	offset := int64(pageID) * PageSize
	_, err := p.file.WriteAt(buf, offset)
	if err != nil {
		return pageID, fmt.Errorf("failed to allocate new page at pageID %v: %w", pageID, err)
	}
	p.pageCount++
	return pageID, nil
}

func (p *Pager) Close() error {
	return p.file.Close()
}

func OpenPager(path string) (*Pager, error) {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("failed to open a file %v: %w", path, err)
	}

	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to get stats of the file %v: %w", path, err)
	}
	if info.Size()%PageSize != 0 {
		file.Close()
		return nil, fmt.Errorf("failed to recognzie file %v, page size is not multiple of %v", path, PageSize)
	}
	pageCount := uint32(info.Size() / PageSize)
	p := &Pager{file, pageCount}
	if p.pageCount == 0 {
		_, err := p.Allocate()
		if err != nil {
			file.Close()
			return nil, err
		}
	}
	return p, nil
}
