package btree

import (
	"bytes"
	"errors"
	"slices"
	"testing"
)

type record struct {
	key, value []byte
}

var testRecords = []record{
	{[]byte("1"), []byte("one")},
	{[]byte("2"), []byte("two")},
	{[]byte("5"), []byte("five")},
	{[]byte("7"), []byte("seven")},
}

func insertTestRecords(t *testing.T, p *page, records []record) {
	t.Helper()
	for _, record := range records {
		if err := p.insert(record.key, record.value); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPage(t *testing.T) {
	p := newPage()
	withoutHeader := pageSize - headerSize
	if got := p.getFreeSpace(); got != withoutHeader {
		t.Fatalf("wrong size, new page should have %v byte header: got %v, want %v", headerSize, got, withoutHeader)
	}
	p.setCellCount(1)
	p.setCellStart(4090)
	// slotsEnd = 26 + 1 × 2 = 28
	// free     = 4090 - 28 = 4062
	if got := p.getFreeSpace(); got != 4062 {
		t.Fatalf("got %v free bytes, want %v", got, 4062)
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

func TestInsert(t *testing.T) {
	p := newPage()
	if err := p.insert([]byte("a"), []byte("1")); err != nil {
		t.Fatal(err)
	}
	if slot := p.getSlot(0); slot != 4090 {
		t.Fatalf("got slot %v, want 4090", slot)
	}
	want := []byte{1, 0, 1, 0, 'a', '1'}
	if data := p.data[4090:]; !bytes.Equal(data, want) {
		t.Fatalf("record doesnt match: got %v want %v", data, want)
	}
	if err := p.insert([]byte("b"), []byte("2")); err != nil {
		t.Fatal(err)
	}
	if slot := p.getSlot(1); slot != 4084 {
		t.Fatalf("got slot %v, want 4084", slot)
	}
	if cellCount := p.getCellCount(); cellCount != 2 {
		t.Fatalf("cell count is %v, want 2", cellCount)
	}
	bigVal := make([]byte, pageSize)
	err := p.insert([]byte("c"), bigVal)
	if !errors.Is(err, errPageFull) {
		t.Fatalf("want errPageFull, got %v", err)
	}
	if cellCount := p.getCellCount(); cellCount != 2 {
		t.Fatalf("page is full, cell count %v, want 2", cellCount)
	}
}

func TestInsertOrder(t *testing.T) {
	p := newPage()
	reversedRecords := slices.Clone(testRecords)
	slices.Reverse(reversedRecords)
	insertTestRecords(t, p, reversedRecords)
	oldKey := reversedRecords[0].key
	newVal := []byte("some_new_value")
	if err := p.insert(oldKey, newVal); err != nil {
		t.Fatal(err)
	}
	i, found := p.search(oldKey)
	if !found {
		t.Fatalf("failed to find inserted key %v", oldKey)
	}
	if _, val := p.getCell(i); !bytes.Equal(val, newVal) {
		t.Fatalf("value is %s, want %s", val, newVal)
	}
	cellCount := int(p.getCellCount())
	recLen := len(reversedRecords)
	if cellCount != recLen {
		t.Fatalf("cel count is %v, want %v", cellCount, recLen)
	}
	sorted := make([]string, recLen)
	for i := range recLen {
		key, _ := p.getCell(i)
		sorted[i] = string(key)
	}
	if !slices.IsSorted(sorted) {
		t.Fatalf("failed to preserve sorted slots: got %v", sorted)
	}
}

func TestDefragment(t *testing.T) {
	p := newPage()
	checkSum := uint32(11)
	lsn := uint64(22)
	nextPageID := pageID(33)
	prevLeafID := pageID(44)
	p.setCheckSum(checkSum)
	p.setLSN(lsn)
	p.setNextPage(nextPageID)
	p.setPrevLeaf(prevLeafID)
	if err := p.defragment(); err != nil {
		t.Fatal(err)
	}
	if p.getCheckSum() != checkSum || p.getLSN() != lsn || p.getNextPage() != nextPageID || p.getPrevLeaf() != prevLeafID {
		t.Fatalf("header changed after defragmentation: checksum got %v, want %v; lsn got %v, want %v; nextPage got %v, want %v; prevLeaf got %v, want %v",
			p.getCheckSum(), checkSum,
			p.getLSN(), lsn,
			p.getNextPage(), nextPageID,
			p.getPrevLeaf(), prevLeafID)
	}
}

func TestInsertDefragment(t *testing.T) {
	p := newPage()
	bigVal := bytes.Repeat([]byte("x"), 3000)
	if err := p.insert([]byte("a"), bigVal); err != nil {
		t.Fatal(err)
	}
	isDeleted := p.delete([]byte("a"))
	if !isDeleted {
		t.Fatalf("failed to delete existing key %s", []byte("a"))
	}
	smallKeyToPreserve := []byte("b")
	smallVal := []byte("small_value")
	if err := p.insert(smallKeyToPreserve, smallVal); err != nil {
		t.Fatal(err)
	}
	bigKeyToPreserve := []byte("c")
	if err := p.insert(bigKeyToPreserve, bigVal); err != nil {
		if errors.Is(err, errPageFull) {
			t.Fatalf("failed to defragment page: %v", err)
		} else {
			t.Fatal(err)
		}
	}
	i, found := p.search(smallKeyToPreserve)
	if !found {
		t.Fatalf("failed to find inserted small key: %s", smallKeyToPreserve)
	}
	storedKey, storedVal := p.getCell(i)
	if !bytes.Equal(smallKeyToPreserve, storedKey) || !bytes.Equal(smallVal, storedVal) {
		t.Fatalf("failed to preserve small key value pair: got %s:%s, want %s:%s", storedKey, storedVal, smallKeyToPreserve, smallVal)
	}
	i, found = p.search(bigKeyToPreserve)
	if !found {
		t.Fatalf("failed to find inserted big key: %s", bigKeyToPreserve)
	}
	storedKey, storedVal = p.getCell(i)
	if !bytes.Equal(bigKeyToPreserve, storedKey) || !bytes.Equal(bigVal, storedVal) {
		t.Fatalf("failed to preserve big key value pair: got %s:%s, want %s:%s", storedKey, storedVal, bigKeyToPreserve, bigVal)
	}
}

func TestSplit(t *testing.T) {
	p := newPage()
	insertTestRecords(t, p, testRecords)
	p.setPageType(pageTypeInternal)
	middle := int(p.getCellCount()) / 2
	right, err := p.split()
	if err != nil {
		t.Fatal(err)
	}
	if got := int(p.getCellCount()); got != middle {
		t.Fatalf("cell count is %v, want %v", got, middle)
	}
	if p.getPageType() != right.getPageType() {
		t.Fatalf("page types should match, got %v != %v", p.getPageType(), right.getPageType())
	}
	for i, record := range testRecords[middle:] {
		key, val := right.getCell(i)
		if !bytes.Equal(key, record.key) || !bytes.Equal(val, record.value) {
			t.Fatalf("right: got %s:%s, want %s:%s", key, val, record.key, record.value)
		}
	}
	for i, record := range testRecords[:middle] {
		key, val := p.getCell(i)
		if !bytes.Equal(key, record.key) || !bytes.Equal(val, record.value) {
			t.Fatalf("left: got %s:%s, want %s:%s", key, val, record.key, record.value)
		}
	}
}

func TestDelete(t *testing.T) {
	p := newPage()
	insertTestRecords(t, p, testRecords)
	isDeleted := p.delete([]byte("three"))
	if isDeleted {
		t.Fatal("deleted unexisting record")
	}
	delKey := testRecords[0].key
	isDeleted = p.delete(delKey)
	if !isDeleted {
		t.Fatalf("failed to delet existing value %s", delKey)
	}
	_, found := p.search(delKey)
	if found {
		t.Fatalf("found key %s that should have been deleted", delKey)
	}
	cutRecords := testRecords[1:]
	if got := int(p.getCellCount()); got != len(cutRecords) {
		t.Fatalf("cell count is %v, want %v", got, len(cutRecords))
	}
	for i, record := range cutRecords {
		key, val := p.getCell(i)
		if !bytes.Equal(key, record.key) || !bytes.Equal(val, record.value) {
			t.Fatalf("get wrong key value pair from the cell %s:%s, want %s:%s", key, val, record.key, record.value)
		}
	}
}

func TestGetCell(t *testing.T) {
	p := newPage()
	insertTestRecords(t, p, testRecords)
	for i, record := range testRecords {
		storedKey, storedVal := p.getCell(i)
		if !bytes.Equal(record.key, storedKey) || !bytes.Equal(record.value, storedVal) {
			t.Fatalf("got %s:%s, want %s:%s", storedKey, storedVal, record.key, record.value)
		}
	}
}

func TestCellSearch(t *testing.T) {
	p := newPage()
	insertTestRecords(t, p, testRecords)
	i, found := p.search(testRecords[0].key)
	if i != 0 || !found {
		t.Fatalf("failed to find key %s or index %d !=0", testRecords[0].key, i)
	}
	i, found = p.search([]byte("3"))
	if i != 2 || found {
		t.Fatalf("wrong position for insertion %v != 2 or found value where should not: found = %v", i, found)
	}
	i, found = p.search([]byte("9"))
	if i != int(p.getCellCount()) || found {
		t.Fatalf("i = %d, want i = %d for key %s", i, p.getCellCount(), []byte("9"))
	}
}
