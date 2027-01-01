package btree

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
)

func TestMeta(t *testing.T) {
	m := meta{magic, formatVersion, pageSize, 1111, 2222, 3333, 4444}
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
		if err := tree.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPutGet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.tdb")
	var records []record
	for i := range 10000 {
		// long key with 200 bytes to fill internal pages full for split test
		bigKey := make([]byte, 200)
		binary.BigEndian.PutUint32(bigKey, uint32(i))
		records = append(records, record{bigKey, fmt.Appendf(nil, "value_%d", i)})
	}
	for i := range 2 {
		tree, err := OpenBtree(path)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			for _, record := range records {
				if err := tree.Put(record.key, record.value); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, record := range records {
			val, err := tree.Get(record.key)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(record.value, val) {
				t.Fatalf("inserted value doesnt, got %s, want %s: after opening %d times(s)", val, record.value, i+1)
			}
		}

		if err := tree.Close(); err != nil {
			t.Fatal(err)
		}
	}
	tree, err := OpenBtree(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tree.Get([]byte("missing_key"))
	if !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("wrong error for unexisting key: got %v, want %v", err, ErrKeyNotFound)
	}
	if err := tree.Close(); err != nil {
		t.Fatal(err)
	}
}
