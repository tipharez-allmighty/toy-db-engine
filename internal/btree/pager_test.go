package btree

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
)

func TestPagerPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.tdb")
	p, err := OpenPager(path)
	if err != nil {
		t.Fatal(err)
	}
	id, err := p.Allocate()
	if err != nil {
		t.Fatal(err)
	}
	if id != 1 {
		t.Fatalf("got page ID %v want 1", id)
	}
	data := bytes.Repeat([]byte("A"), PageSize)
	if err := p.WritePage(id, data); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	p, err = OpenPager(path)
	if err != nil {
		t.Fatal(err)
	}
	writtenData, err := p.ReadPage(id)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, writtenData) {
		t.Fatal("written and loaded data are not the same")
	}
	// check error for unexsitng id
	_, err = p.ReadPage(999)
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatal("wrong error for unexsitng id")
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
}
