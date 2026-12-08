package leveldb

import (
	"bytes"
)

// rangeDel records a deletion covering the half-open user-key interval
// [start, end) at the given sequence number. Range deletions are kept
// separately from point entries so they never shadow writes that happen after
// the deletion.
type rangeDel struct {
	start []byte
	end   []byte
	seq   uint64
}

func makeRangeDel(start, end []byte, seq uint64) rangeDel {
	return rangeDel{
		start: append([]byte(nil), start...),
		end:   append([]byte(nil), end...),
		seq:   seq,
	}
}

func (d rangeDel) contains(icmp *iComparer, key []byte) bool {
	return icmp.uCompare(key, d.start) >= 0 && icmp.uCompare(key, d.end) < 0
}

func (d rangeDel) overlaps(icmp *iComparer, start, limit []byte) bool {
	if start != nil && icmp.uCompare(d.end, start) <= 0 {
		return false
	}
	if limit != nil && icmp.uCompare(d.start, limit) >= 0 {
		return false
	}
	return true
}

type rangeDels []rangeDel

// maxSeq returns the newest deletion covering key that is visible at maxSeq.
func (rs rangeDels) maxSeq(icmp *iComparer, key []byte, maxSeq uint64) uint64 {
	var seq uint64
	for _, d := range rs {
		if d.seq <= maxSeq && d.seq > seq && d.contains(icmp, key) {
			seq = d.seq
		}
	}
	return seq
}

func (rs rangeDels) maxSeqOverall() uint64 {
	var seq uint64
	for _, d := range rs {
		if d.seq > seq {
			seq = d.seq
		}
	}
	return seq
}

func (rs rangeDels) overlaps(icmp *iComparer, start, limit []byte) bool {
	for _, d := range rs {
		if d.overlaps(icmp, start, limit) {
			return true
		}
	}
	return false
}

func mergeRangeDels(base, added rangeDels) rangeDels {
	if len(added) == 0 {
		return base
	}
	out := make(rangeDels, len(base), len(base)+len(added))
	copy(out, base)
	for _, a := range added {
		dup := false
		for _, b := range out {
			if b.seq == a.seq && bytes.Equal(b.start, a.start) && bytes.Equal(b.end, a.end) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, a)
		}
	}
	return out
}
