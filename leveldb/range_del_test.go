package leveldb

import (
	"fmt"
	"testing"

	"github.com/syndtr/goleveldb/leveldb/opt"
	"github.com/syndtr/goleveldb/leveldb/util"
)

func TestRangeDeleteBasic(t *testing.T) {
	db, err := OpenFile(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for i := 0; i < 10; i++ {
		if err := db.Put([]byte(fmt.Sprintf("a%02d", i)), []byte("old"), nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Put([]byte("b00"), []byte("keep"), nil); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteRange([]byte("a"), []byte("b")); err != nil {
		t.Fatal(err)
	}

	it := db.NewIterator(util.BytesPrefix([]byte("a")), nil)
	if it.Next() {
		t.Fatalf("unexpected key after range delete: %q", it.Key())
	}
	it.Release()

	if v, err := db.Get([]byte("b00"), nil); err != nil || string(v) != "keep" {
		t.Fatalf("key at range limit changed: v=%q err=%v", v, err)
	}

	for i := 0; i < 10; i++ {
		key := []byte(fmt.Sprintf("a%02d", i))
		if err := db.Put(key, []byte("new"), nil); err != nil {
			t.Fatal(err)
		}
		if v, err := db.Get(key, nil); err != nil || string(v) != "new" {
			t.Fatalf("new write %q not visible: v=%q err=%v", key, v, err)
		}
	}

	it = db.NewIterator(util.BytesPrefix([]byte("a")), nil)
	var n int
	for it.Next() {
		n++
		if string(it.Value()) != "new" {
			t.Fatalf("unexpected value for %q: %q", it.Key(), it.Value())
		}
	}
	it.Release()
	if n != 10 {
		t.Fatalf("got %d keys, want 10", n)
	}
}

func TestRangeDeleteSnapshotAndReopen(t *testing.T) {
	path := t.TempDir()
	db, err := OpenFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 50; i++ {
		key := []byte(fmt.Sprintf("p%03d", i))
		if err := db.Put(key, []byte("old"), nil); err != nil {
			t.Fatal(err)
		}
	}
	snap, err := db.GetSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Release()

	if err := db.DeleteRange([]byte("p"), []byte("q")); err != nil {
		t.Fatal(err)
	}

	it := snap.NewIterator(util.BytesPrefix([]byte("p")), nil)
	var n int
	for it.Next() {
		n++
	}
	it.Release()
	if n != 50 {
		t.Fatalf("snapshot lost keys after range delete: got %d, want 50", n)
	}

	it = db.NewIterator(util.BytesPrefix([]byte("p")), nil)
	n = 0
	for it.Next() {
		n++
	}
	it.Release()
	if n != 0 {
		t.Fatalf("latest view still has %d deleted keys", n)
	}

	snap.Release()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = OpenFile(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	it = db.NewIterator(util.BytesPrefix([]byte("p")), nil)
	n = 0
	for it.Next() {
		n++
	}
	it.Release()
	if n != 0 {
		t.Fatalf("range delete resurrected after reopen: got %d keys", n)
	}
}

func TestRangeDeleteBatch(t *testing.T) {
	db, err := OpenFile(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	for i := 0; i < 20; i++ {
		if err := db.Put([]byte(fmt.Sprintf("k%02d", i)), []byte("old"), nil); err != nil {
			t.Fatal(err)
		}
	}
	b := new(Batch)
	for i := 0; i < 20; i++ {
		key := []byte(fmt.Sprintf("k%02d", i))
		b.DeleteRange(key, append(key, 0))
	}
	b.Put([]byte("k00"), []byte("after"))
	if err := db.Write(b, nil); err != nil {
		t.Fatal(err)
	}

	if v, err := db.Get([]byte("k00"), nil); err != nil || string(v) != "after" {
		t.Fatalf("write after range delete in same batch not visible: %q %v", v, err)
	}
	for i := 1; i < 20; i++ {
		if _, err := db.Get([]byte(fmt.Sprintf("k%02d", i)), nil); err != ErrNotFound {
			t.Fatalf("k%02d not deleted: %v", i, err)
		}
	}
}

func TestRangeDeleteBatchBoundary(t *testing.T) {
	db, err := OpenFile(t.TempDir(), &opt.Options{WriteBuffer: 16 << 10})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	b := new(Batch)
	b.Put([]byte("a+"), []byte("old"))
	b.DeleteRange([]byte("a"), []byte("b"))
	b.Put([]byte("a-"), []byte("new"))
	if err := db.Write(b, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Get([]byte("a+"), nil); err != ErrNotFound {
		t.Fatalf("a+ not deleted: %v", err)
	}
	if v, err := db.Get([]byte("a-"), nil); err != nil || string(v) != "new" {
		t.Fatalf("a- not visible: %q %v", v, err)
	}
}

func TestRangeDeleteCompaction(t *testing.T) {
	path := t.TempDir()
	o := &opt.Options{
		WriteBuffer:         64 << 10,
		CompactionTableSize: 64 << 10,
		CompactionTotalSize: 128 << 10,
		CompactionL0Trigger: 2,
	}
	db, err := OpenFile(path, o)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5000; i++ {
		key := []byte(fmt.Sprintf("p%06d", i))
		if err := db.Put(key, []byte("value-value-value"), nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.CompactRange(util.Range{Start: []byte("p"), Limit: []byte("q")}); err != nil {
		t.Fatal(err)
	}
	if err := db.Put([]byte("q000000"), []byte("keep"), nil); err != nil {
		t.Fatal(err)
	}
	if err := db.CompactRange(util.Range{Start: []byte("p"), Limit: []byte("q")}); err != nil {
		t.Fatal(err)
	}

	snap, err := db.GetSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteRange([]byte("p"), []byte("q")); err != nil {
		t.Fatal(err)
	}
	if err := db.CompactRange(util.Range{Start: []byte("p"), Limit: []byte("q")}); err != nil {
		t.Fatal(err)
	}

	var n int
	it := snap.NewIterator(util.BytesPrefix([]byte("p")), nil)
	for it.Next() {
		n++
	}
	it.Release()
	snap.Release()
	if n != 5000 {
		t.Fatalf("snapshot lost keys during compaction: got %d, want 5000", n)
	}

	it = db.NewIterator(util.BytesPrefix([]byte("p")), nil)
	for it.Next() {
		n++
	}
	it.Release()
	if n != 0 {
		t.Fatalf("latest view still has deleted keys after compaction")
	}
	if v, err := db.Get([]byte("q000000"), nil); err != nil || string(v) != "keep" {
		t.Fatalf("limit key changed: %q %v", v, err)
	}

	var stats DBStats
	if err := db.Stats(&stats); err != nil {
		t.Fatal(err)
	}
	var total int64
	for _, s := range stats.LevelSizes {
		total += s
	}
	if total > 200<<10 {
		t.Fatalf("range data not reclaimed, level sizes total=%d", total)
	}

	if err := db.Put([]byte("p000000"), []byte("after"), nil); err != nil {
		t.Fatal(err)
	}
	if v, err := db.Get([]byte("p000000"), nil); err != nil || string(v) != "after" {
		t.Fatalf("new write after compaction not visible: %q %v", v, err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err = OpenFile(path, o)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if v, err := db.Get([]byte("p000000"), nil); err != nil || string(v) != "after" {
		t.Fatalf("post-compaction write lost after reopen: %q %v", v, err)
	}
	for i := 1; i < 5000; i++ {
		if _, err := db.Get([]byte(fmt.Sprintf("p%06d", i)), nil); err != ErrNotFound {
			t.Fatalf("p%06d resurrected after reopen: %v", i, err)
		}
	}
}
