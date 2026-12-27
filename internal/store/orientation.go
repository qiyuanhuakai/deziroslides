package store

import (
	"bytes"
	"encoding/binary"
)

// EXIF orientation is recorded separately from the unmodified source bytes.
// Malformed and unknown metadata fall back to the undecorated raster.
func imageOrientation(data []byte) int {
	tiff := func(b []byte) int {
		b = bytes.TrimPrefix(b, []byte("Exif\x00\x00"))
		if len(b) < 8 {
			return 1
		}
		var ord binary.ByteOrder
		switch string(b[:4]) {
		case "II*\x00":
			ord = binary.LittleEndian
		case "MM\x00*":
			ord = binary.BigEndian
		default:
			return 1
		}
		pos := int(ord.Uint32(b[4:]))
		if pos < 8 || pos > len(b)-2 {
			return 1
		}
		n := int(ord.Uint16(b[pos:]))
		pos += 2
		for j := 0; j < n && pos <= len(b)-12; j++ {
			e := b[pos : pos+12]
			if ord.Uint16(e) == 0x112 && ord.Uint16(e[2:]) == 3 && ord.Uint32(e[4:]) == 1 {
				if v := int(ord.Uint16(e[8:])); v > 0 && v <= 8 {
					return v
				}
			}
			pos += 12
		}
		return 1
	}
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xd8}):
		b := data[2:]
		for len(b) >= 4 && b[0] == 0xff {
			code := b[1]
			if code == 0xff {
				b = b[1:]
				continue
			}
			if code == 0xda || code == 0xd9 {
				return 1
			}
			size := int(binary.BigEndian.Uint16(b[2:]))
			if size < 2 || size > len(b)-2 {
				return 1
			}
			chunk := b[4 : size+2]
			if code == 0xe1 && bytes.HasPrefix(chunk, []byte("Exif\x00\x00")) {
				return tiff(chunk)
			}
			b = b[size+2:]
		}
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		for b := data[8:]; len(b) >= 12; {
			size := int(binary.BigEndian.Uint32(b))
			if size < 0 || size > len(b)-12 {
				return 1
			}
			if string(b[4:8]) == "eXIf" {
				return tiff(b[8 : 8+size])
			}
			b = b[12+size:]
		}
	case len(data) > 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		for b := data[12:]; len(b) >= 8; {
			size := int(binary.LittleEndian.Uint32(b[4:]))
			if size < 0 || size > len(b)-8 {
				return 1
			}
			if string(b[:4]) == "EXIF" {
				return tiff(b[8 : 8+size])
			}
			end := 8 + size + (size % 2)
			if end >= len(b) {
				break
			}
			b = b[end:]
		}
	}
	return 1
}
func Orientation(a O) int {
	v := int(Num(a["x-orientation"], 1))
	if v > 0 && v <= 8 {
		return v
	}
	return 1
}
