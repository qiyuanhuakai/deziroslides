package dzs

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io"
	"math"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

var (
	u16           = binary.LittleEndian.Uint16
	u32           = binary.LittleEndian.Uint32
	u64           = binary.LittleEndian.Uint64
	numbered      = regexp.MustCompile(`^(slides|scenes|datasets)/([0-9]{8})\.msgpack$`)
	thumbnail     = regexp.MustCompile(`^previews/slides/([0-9]{8})\.webp$`)
	mediaName     = regexp.MustCompile(`^assets/sha256/([a-f0-9]{2})/([a-f0-9]{64})$`)
	extensionName = regexp.MustCompile(`^extensions/[a-z0-9][a-z0-9_.-]*(/[a-z0-9][a-z0-9_.-]*)+$`)
	digestPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
	reserved      = regexp.MustCompile(`^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)`)
)

func safeName(n string) bool {
	if n == Manifest || n == Document || n == Cover {
		return true
	}
	if len(n) > 1024 || !filepath.IsLocal(n) {
		return false
	}
	if x := numbered.FindStringSubmatch(n); x != nil {
		return x[2] != "00000000"
	}
	if x := thumbnail.FindStringSubmatch(n); x != nil {
		return x[1] != "00000000"
	}
	if x := mediaName.FindStringSubmatch(n); x != nil {
		return x[1] == x[2][:2]
	}
	if !extensionName.MatchString(n) {
		return false
	}
	for _, s := range strings.Split(n, "/") {
		if len(s) > 255 || strings.HasSuffix(s, ".") || reserved.MatchString(s) {
			return false
		}
	}
	return true
}

func readAt(r io.ReaderAt, off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || n > 64<<20 {
		return nil, limit("/directory")
	}
	b := make([]byte, int(n))
	if _, e := r.ReadAt(b, off); e != nil {
		return nil, invalid("/directory")
	}
	return b, nil
}

// Scan and budget the actual central directory before archive/zip can make
// allocations based on untrusted entry counts, sizes or comments.
func directory(r io.ReaderAt, size int64, l Limits) ([]byte, int64, int, error) {
	bad := func() ([]byte, int64, int, error) { return nil, 0, 0, invalid("/directory") }
	if size < 22 {
		return bad()
	}
	start := max(0, size-65557)
	tail, e := readAt(r, start, size-start)
	if e != nil {
		return bad()
	}
	pos := bytes.LastIndex(tail, []byte("PK\x05\x06"))
	if pos < 0 || pos+22 > len(tail) {
		return bad()
	}
	end := tail[pos:]
	at := int64(pos) + start
	if len(end) != 22+int(u16(end[20:])) || u32(end[4:]) != 0 || u16(end[8:]) != u16(end[10:]) {
		return bad()
	}
	total, length, off := uint64(u16(end[10:])), uint64(u32(end[12:])), uint64(u32(end[16:]))
	if total == math.MaxUint16 || length == math.MaxUint32 || off == math.MaxUint32 {
		loc, e := readAt(r, at-20, 20)
		if e != nil || u32(loc) != 0x07064b50 || u32(loc[4:]) != 0 || u32(loc[16:]) != 1 {
			return bad()
		}
		ext := int64(u64(loc[8:]))
		z, e := readAt(r, ext, 56)
		if e != nil || u32(z) != 0x06064b50 || u64(z[4:]) != uint64(at-ext-32) || ext+56 > at-20 || u64(z[16:]) != 0 || u64(z[24:]) != u64(z[32:]) {
			return bad()
		}
		total, length, off = u64(z[32:]), u64(z[40:]), u64(z[48:])
		at = ext
	}
	if total > uint64(l.Entries) || length > uint64(l.Directory) {
		return nil, 0, 0, limit("/directory")
	}
	if total == 0 || length < 46*total || off > uint64(at) || length != uint64(at)-off {
		return bad()
	}
	cd, e := readAt(r, int64(off), int64(length))
	if e != nil {
		return bad()
	}
	return cd, int64(off), int(total), nil
}

// ZIP64 fields occur only for corresponding sentinel fields, in order.
func sizes(extra []byte, raw, packed, offset uint64) (uint64, uint64, uint64, bool) {
	seen := false
	for len(extra) > 0 {
		if len(extra) < 4 {
			return 0, 0, 0, false
		}
		id, n := u16(extra), int(u16(extra[2:]))
		extra = extra[4:]
		if n > len(extra) {
			return 0, 0, 0, false
		}
		item := extra[:n]
		extra = extra[n:]
		if id == 0x7075 || id == 0x9901 {
			return 0, 0, 0, false
		}
		if id != 1 {
			continue
		}
		if seen {
			return 0, 0, 0, false
		}
		seen = true
		for _, v := range []*uint64{&raw, &packed, &offset} {
			if *v == math.MaxUint32 {
				if len(item) < 8 {
					return 0, 0, 0, false
				}
				*v = u64(item)
				item = item[8:]
			}
		}
	}
	if !seen && (raw == math.MaxUint32 || packed == math.MaxUint32 || offset == math.MaxUint32) {
		return 0, 0, 0, false
	}
	return raw, packed, offset, true
}

type part struct {
	name                      string
	start, data, end          int64
	raw, packed               uint64
	crc                       uint32
	flags, method, time, date uint16
}

func checkLocal(r io.ReaderAt, p *part, until int64) error {
	h, e := readAt(r, p.start, 30)
	if e != nil || u32(h) != 0x04034b50 || u16(h[6:]) != p.flags || u16(h[8:]) != p.method || u16(h[10:]) != p.time || u16(h[12:]) != p.date {
		return invalid(p.name)
	}
	n, x := int64(u16(h[26:])), int64(u16(h[28:]))
	if n != int64(len(p.name)) || p.start+30+n+x > until {
		return invalid(p.name)
	}
	h2, e := readAt(r, p.start+30, n+x)
	if e != nil || string(h2[:n]) != p.name {
		return invalid(p.name)
	}
	raw, packed, _, ok := sizes(h2[n:], uint64(u32(h[22:])), uint64(u32(h[18:])), 0)
	if !ok {
		return invalid(p.name)
	}
	crc := u32(h[14:])
	descriptor := p.flags&8 != 0
	if (!descriptor || crc != 0) && crc != p.crc || (!descriptor || packed != 0) && packed != p.packed || (!descriptor || raw != 0) && raw != p.raw {
		return invalid(p.name)
	}
	p.data = p.start + 30 + n + x
	if p.packed > uint64(until-p.data) {
		return invalid(p.name)
	}
	p.end = p.data + int64(p.packed)
	if descriptor {
		// Unknown size when streamed. The descriptor belongs to this record.
		first, e := readAt(r, p.end, 4)
		if e != nil {
			return invalid(p.name)
		}
		if u32(first) == 0x08074b50 {
			p.end += 4
		}
		width := int64(12)
		if p.raw >= math.MaxUint32 || p.packed >= math.MaxUint32 || u32(h[22:]) == math.MaxUint32 || u32(h[18:]) == math.MaxUint32 {
			width = 20
		}
		desc, e := readAt(r, p.end, width)
		if e != nil || u32(desc) != p.crc {
			return invalid(p.name)
		}
		if width == 12 {
			if uint64(u32(desc[4:])) != p.packed || uint64(u32(desc[8:])) != p.raw {
				return invalid(p.name)
			}
		} else if u64(desc[4:]) != p.packed || u64(desc[12:]) != p.raw {
			return invalid(p.name)
		}
		p.end += width
	}
	if p.end > until {
		return invalid(p.name)
	}
	return nil
}
func checkZIP(r io.ReaderAt, size int64, l Limits) (map[string]*zip.File, error) {
	cd, end, count, e := directory(r, size, l)
	if e != nil {
		return nil, e
	}
	parts := make([]part, 0, min(count, 1024))
	seen := map[string]bool{}
	budget := l.Total
	for len(cd) > 0 {
		if len(parts) >= count || len(cd) < 46 || u32(cd) != 0x02014b50 || u16(cd[34:]) != 0 {
			return nil, invalid("/directory")
		}
		n, x, c := int(u16(cd[28:])), int(u16(cd[30:])), int(u16(cd[32:]))
		length := 46 + n + x + c
		if length > len(cd) || n > 1024 {
			return nil, unsafePath()
		}
		name := string(cd[46 : 46+n])
		if !safeName(name) {
			return nil, unsafePath()
		}
		if seen[name] {
			return nil, invalid(name)
		}
		seen[name] = true
		packed32, raw32, at32 := u32(cd[20:]), u32(cd[24:]), u32(cd[42:])
		raw, packed, start, ok := sizes(cd[46+n:46+n+x], uint64(raw32), uint64(packed32), uint64(at32))
		if !ok || start >= uint64(end) || packed > uint64(end)-start {
			return nil, invalid(name)
		}
		flags, method := u16(cd[8:]), u16(cd[10:])
		if flags & ^uint16(0x80e) != 0 || method != zip.Store && method != zip.Deflate || method == zip.Store && packed != raw {
			return nil, invalid(name)
		}
		if len(parts) == 0 && (name != Manifest || start != 0 || method != zip.Store) {
			return nil, invalid(Manifest)
		}
		if raw > uint64(l.size(name)) || raw > uint64(budget) || raw > uint64(l.RatioThreshold) && packed < (raw+uint64(l.Ratio)-1)/uint64(l.Ratio) {
			return nil, limit(name)
		}
		budget -= int64(raw)
		parts = append(parts, part{name: name, start: int64(start), raw: raw, packed: packed, flags: flags, method: method, crc: u32(cd[16:]), time: u16(cd[12:]), date: u16(cd[14:])})
		cd = cd[length:]
	}
	if len(parts) != count {
		return nil, invalid("/directory")
	}
	slices.SortFunc(parts, func(a, b part) int { return int(a.start - b.start) })
	for i := range parts {
		start := int64(0)
		if i > 0 {
			start = parts[i-1].end
		}
		if parts[i].start != start {
			return nil, invalid(parts[i].name)
		}
		if err := checkLocal(r, &parts[i], end); err != nil {
			return nil, err
		}
	}
	if parts[len(parts)-1].end != end {
		return nil, invalid("/directory")
	}
	zr, e := zip.NewReader(r, size)
	if e != nil || len(zr.File) != count {
		return nil, invalid("/directory")
	}
	files := make(map[string]*zip.File, count)
	for _, f := range zr.File {
		if !f.Mode().IsRegular() || f.ExternalAttrs&0x10 != 0 || files[f.Name] != nil {
			return nil, unsafePath()
		}
		files[f.Name] = f
	}
	for _, p := range parts {
		f := files[p.name]
		if f == nil {
			return nil, invalid(p.name)
		}
		offset, e := f.DataOffset()
		if e != nil || offset != p.data || f.UncompressedSize64 != p.raw || f.CompressedSize64 != p.packed || f.CRC32 != p.crc || f.Method != p.method {
			return nil, invalid(p.name)
		}
	}
	return files, nil
}
