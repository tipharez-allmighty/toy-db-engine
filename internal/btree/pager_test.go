package btree

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
)

func TestPagerPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.tdb")
	p, err := openPager(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.allocate()
	if err != nil {
		t.Fatal(err)
	}
	if id != 1 {
		t.Fatalf("got page ID %v want 1", id)
	}
	data := bytes.Repeat([]byte("A"), pageSize)
	if err := p.writePage(id, data); err != nil {
		t.Fatal(err)
	}
	if err := p.sync(); err != nil {
		t.Fatal(err)
	}
	if err := p.close(); err != nil {
		t.Fatal(err)
	}
	p, err = openPager(path)
	if err != nil {
		t.Fatal(err)
	}
	writtenData, err := p.readPage(id)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, writtenData) {
		t.Fatal("written and loaded data are not the same")
	}
	// check error for unexsitng id
	_, err = p.readPage(999)
	if !errors.Is(err, errPageNotFound) {
		t.Fatal("wrong error for unexsitng id")
	}
	if err := p.close(); err != nil {
		t.Fatal(err)
	}
}
