package btree

import (
	"bytes"
	"errors"
	"testing"
)

func TestPage(t *testing.T) {
	p := newPage()
	if got := p.getFreeSpace(); got != 4092 {
		t.Fatalf("wrong size, new page should have 4 byte header %v != 4096 - 4", got)
	}
	p.setCellCount(1)
	p.setCellStart(4095)
	// slotsEnd = 4 + 1 × 2 = 6
	// free     = 4095 - 6  = 4089
	if got := p.getFreeSpace(); got != 4089 {
		t.Fatalf("got %v free bytes, want 4089", got)
	}
}

func TestSlots(t *testing.T) {
	p := newPage()
	p.setSlot(0, 4090)
	p.setSlot(1, 4000)
	if got := p.getSlot(0); got != 4090 {
		t.Fatalf("slot got %v, want 4090", got)
	}
	if got := p.getSlot(1); got != 4000 {
		t.Fatalf("slot got %v, want 4000", got)
	}
	if got := p.getCellStart(); got != pageSize {
		t.Fatalf("cell start got %v, want %v", got, pageSize)
	}
}

func TestCellAppend(t *testing.T) {
	p := newPage()
	if err := p.appendCell([]byte("a"), []byte("1")); err != nil {
		t.Fatal(err)
	}
	if slot := p.getSlot(0); slot != 4090 {
		t.Fatalf("got slot %v, want 4090", slot)
	}
	want := []byte{1, 0, 1, 0, 'a', '1'}
	if data := p.data[4090:]; !bytes.Equal(data, want) {
		t.Fatalf("record doesnt match: got %v want %v", data, want)
	}
	if err := p.appendCell([]byte("b"), []byte("2")); err != nil {
		t.Fatal(err)
	}
	if slot := p.getSlot(1); slot != 4084 {
		t.Fatalf("got slot %v, want 4084", slot)
	}
	if cellCount := p.getCellCount(); cellCount != 2 {
		t.Fatalf("cell count is %v, want 2", cellCount)
	}
	bigVal := make([]byte, pageSize)
	err := p.appendCell([]byte("c"), bigVal)
	if !errors.Is(err, errPageFull) {
		t.Fatalf("want errPageFull, got %v", err)
	}
	if cellCount := p.getCellCount(); cellCount != 2 {
		t.Fatalf("page is full, cell count %v, want 2", cellCount)
	}
}
