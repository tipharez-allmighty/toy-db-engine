package btree

import (
	"bytes"
	"errors"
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
