// Package reclaim 計算刪除一組項目實際會釋放多少空間。
//
// 硬連結的檔案要等所有連結都刪除才會釋放，所以答案取決於整組項目，
// 不能把各項目的大小相加。
package reclaim

import "phillychi3/moredesk/internal/core"

type Ref struct {
	file, count, total uint32
	size               int64
}

type Index struct{ ids map[core.FileID]uint32 }

func NewIndex() *Index { return &Index{ids: map[core.FileID]uint32{}} }

func (x *Index) Refs(links []core.Link) []Ref {
	out := make([]Ref, len(links))
	for i, l := range links {
		id, ok := x.ids[l.File]
		if !ok {
			id = uint32(len(x.ids))
			x.ids[l.File] = id
		}
		out[i] = Ref{file: id, count: l.Count, total: l.Total, size: l.Size}
	}
	return out
}

type Deleted struct{ counts []uint32 }

func (d *Deleted) Add(refs []Ref) {
	for _, r := range refs {
		d.counts = grow(d.counts, r.file)
		d.counts[r.file] += r.count
	}
}

func (d *Deleted) of(file uint32) uint32 {
	if d == nil || int(file) >= len(d.counts) {
		return 0
	}
	return d.counts[file]
}

func (d *Deleted) Alone(refs []Ref) (bytes int64) {
	for _, r := range refs {
		if r.count+d.of(r.file) >= r.total {
			bytes += r.size
		}
	}
	return bytes
}

type Tally struct {
	deleted *Deleted
	bytes   int64
	counts  []uint32
}

func NewTally(deleted *Deleted) *Tally { return &Tally{deleted: deleted} }

func (t *Tally) Add(exclusive int64, refs []Ref) {
	t.bytes += exclusive
	for _, r := range refs {
		t.counts = grow(t.counts, r.file)
		before := t.counts[r.file]
		after := before + r.count
		t.counts[r.file] = after
		if need := r.total - min(r.total, t.deleted.of(r.file)); before < need && after >= need {
			t.bytes += r.size
		}
	}
}

func (t *Tally) Bytes() int64 {
	if t == nil {
		return 0
	}
	return t.bytes
}

func grow(s []uint32, i uint32) []uint32 {
	if n := int(i) + 1; n > len(s) {
		s = append(s, make([]uint32, n-len(s))...)
	}
	return s
}
