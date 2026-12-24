package reclaim

import (
	"testing"

	"phillychi3/moredesk/internal/core"
)

func TestSharedFiles(t *testing.T) {
	x := NewIndex()
	file := func(n byte) core.FileID { return core.FileID{ID: [16]byte{n}} }
	store := x.Refs([]core.Link{{File: file(1), Size: 100, Count: 1, Total: 3}, {File: file(2), Size: 10, Count: 1, Total: 3}})
	a := x.Refs([]core.Link{{File: file(2), Size: 10, Count: 1, Total: 3}, {File: file(1), Size: 100, Count: 2, Total: 3}})

	freed := func(d *Deleted, sets ...[]Ref) int64 {
		tally := NewTally(d)
		for _, s := range sets {
			tally.Add(1, s)
		}
		return tally.Bytes()
	}
	if got := freed(nil, store); got != 1 {
		t.Errorf("只刪快取：%d", got)
	}
	if got := freed(nil, a); got != 1 {
		t.Errorf("只刪專案：%d", got)
	}
	if got := freed(nil, store, a); got != 102 {
		t.Errorf("一起刪：%d", got)
	}
	var d Deleted
	if got := d.Alone(store); got != 0 {
		t.Errorf("Alone：%d", got)
	}
	d.Add(a)
	if got := d.Alone(store); got != 110-10 {
		t.Errorf("刪除後的 Alone：%d", got)
	}
	if got := freed(&d, store); got != 101 {
		t.Errorf("專案先刪掉之後再刪快取：%d", got)
	}
}
