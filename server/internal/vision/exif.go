package vision

import (
	"encoding/binary"
)

// exifOrientation extracts the EXIF orientation tag of a JPEG file.
// It returns 1 when the file carries no EXIF block or no orientation tag.
func exifOrientation(data []byte) int {
	if !isJPEG(data) {
		return 1
	}
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xff {
			return 1
		}
		marker := data[i+1]
		if marker == 0xd8 || marker == 0x01 || (marker >= 0xd0 && marker <= 0xd7) {
			i += 2
			continue
		}
		if marker == 0xda || marker == 0xd9 {
			return 1
		}
		if i+4 > len(data) {
			return 1
		}
		size := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		if size < 2 || i+2+size > len(data) {
			return 1
		}
		if marker == 0xe1 {
			if o := tiffOrientation(data[i+4 : i+2+size]); o != 0 {
				return o
			}
		}
		i += 2 + size
	}
	return 1
}

// tiffOrientation parses the first TIFF header of an APP1 payload.
func tiffOrientation(payload []byte) int {
	if len(payload) < 14 {
		return 0
	}
	var bo binary.ByteOrder
	switch {
	case payload[0] == 'I' && payload[1] == 'I':
		bo = binary.LittleEndian
	case payload[0] == 'M' && payload[1] == 'M':
		bo = binary.BigEndian
	default:
		return 0
	}
	if bo.Uint16(payload[2:4]) != 42 {
		return 0
	}
	off := int(bo.Uint32(payload[4:8]))
	if off < 8 || off+2 > len(payload) {
		return 0
	}
	count := int(bo.Uint16(payload[off : off+2]))
	entry := off + 2
	for n := 0; n < count; n++ {
		p := entry + n*12
		if p+12 > len(payload) {
			return 0
		}
		if bo.Uint16(payload[p:p+2]) == 0x0112 {
			return int(bo.Uint16(payload[p+8 : p+10]))
		}
	}
	return 0
}
