package btree

import (
	"bytes"
	"errors"
	"path/filepath"
	"testing"
)

func TestMeta(t *testing.T) {
	m := meta{magic, formatVersion, pageSize, 1111}
	decoded, err := decodeMeta(m.encode())
	if err != nil {
		t.Fatal(err)
	}
	if decoded != m {
		t.Fatalf("metadata is %v, want %v", decoded, m)
	}
	_, err = decodeMeta(bytes.Repeat([]byte("a"), pageSize))
	if !errors.Is(err, ErrWrongMetadata) {
		t.Fatalf("wrong err, got %v, want %v", err, ErrWrongMetadata)
	}
}

func TestOpenBtree(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.tdb")
	for i := range 2 {
		tree, err := OpenBtree(path)
		if err != nil {
			t.Fatal(err)
		}
		if tree.root != 1 {
			t.Fatalf("root is %v, want 1: after opening %v time(s)", tree.root, i+1)
		}
		if err := tree.pager.close(); err != nil {
			t.Fatal(err)
		}
	}
}
