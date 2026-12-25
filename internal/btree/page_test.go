package btree

import "testing"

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
