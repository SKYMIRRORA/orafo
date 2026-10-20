package harness

import (
	"bytes"
	"encoding/binary"
)

// JPEG pixels are passed through unchanged. Read actual APP1 segments (not an
// arbitrary byte match) and accept only an absent or normal EXIF orientation.
// Malformed metadata must not turn into a guessed orientation.
func validateReferenceJPEGOrientation(data []byte) error {
	invalid := func() error {
		return &RuntimeError{"REFERENCE_ORIENTATION_UNVERIFIED", "JPEG的EXIF方向元数据损坏或无法核验；原图未被变换，请修复原件后重新绑定"}
	}
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return invalid()
	}
	for pos := 2; pos < len(data); {
		if data[pos] != 0xff {
			return invalid()
		}
		for pos < len(data) && data[pos] == 0xff {
			pos++
		}
		if pos >= len(data) {
			return invalid()
		}
		marker := data[pos]
		pos++
		if marker == 0xda || marker == 0xd9 { // entropy stream / end
			return nil
		}
		if marker == 0x01 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if marker == 0 || marker == 0xd8 || pos+2 > len(data) {
			return invalid()
		}
		length := int(binary.BigEndian.Uint16(data[pos : pos+2]))
		if length < 2 || length > len(data)-pos {
			return invalid()
		}
		payload := data[pos+2 : pos+length]
		if marker == 0xe1 && bytes.HasPrefix(payload, []byte("Exif")) {
			if len(payload) < 6 || !bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
				return invalid()
			}
			if err := validateReferenceTIFF(payload[6:]); err != nil {
				return err
			}
		}
		pos += length
	}
	return invalid()
}

func validateReferenceTIFF(data []byte) error {
	invalid := func() error {
		return &RuntimeError{"REFERENCE_ORIENTATION_UNVERIFIED", "JPEG的EXIF方向元数据损坏或无法核验；原图未被变换，请修复原件后重新绑定"}
	}
	if len(data) < 8 {
		return invalid()
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return invalid()
	}
	if order.Uint16(data[2:4]) != 42 {
		return invalid()
	}
	first := order.Uint32(data[4:8])
	if first < 8 {
		return invalid()
	}
	queue := []uint32{first}
	seen := map[uint32]bool{}
	widths := [...]uint64{0, 1, 1, 2, 4, 8, 1, 1, 2, 4, 8, 4, 8, 4}
	for len(queue) > 0 {
		offset := queue[0]
		queue = queue[1:]
		if offset < 8 || uint64(offset)+2 > uint64(len(data)) || seen[offset] || len(seen) >= 64 {
			return invalid()
		}
		seen[offset] = true
		count := uint64(order.Uint16(data[offset : offset+2]))
		end := uint64(offset) + 2 + count*12
		if end+4 > uint64(len(data)) {
			return invalid()
		}
		for pos := uint64(offset) + 2; pos < end; pos += 12 {
			entry := data[pos : pos+12]
			tag, kind, n := order.Uint16(entry[:2]), order.Uint16(entry[2:4]), uint64(order.Uint32(entry[4:8]))
			if kind == 0 || int(kind) >= len(widths) {
				return invalid()
			}
			size := n * widths[kind]
			value := entry[8:12]
			if size > 4 {
				start := uint64(order.Uint32(value))
				if start < 8 || start+size > uint64(len(data)) {
					return invalid()
				}
				value = data[start : start+size]
			}
			if tag == 0x0112 {
				if kind != 3 || n != 1 {
					return invalid()
				}
				if orientation := order.Uint16(value[:2]); orientation != 1 {
					return &RuntimeError{"REFERENCE_ORIENTATION_UNVERIFIED", "JPEG的EXIF方向要求旋转或翻转；当前保留原字节，不自动变换，请明确导出方向正确的原件后重新绑定"}
				}
			}
			// Exif/GPS/Interoperability and SubIFD pointers are TIFF-relative.
			if tag == 0x8769 || tag == 0x8825 || tag == 0xa005 || tag == 0x014a {
				if (kind != 4 && kind != 13) || n == 0 || n > 64 || tag != 0x014a && n != 1 {
					return invalid()
				}
				for p := uint64(0); p < n*4; p += 4 {
					queue = append(queue, order.Uint32(value[p:p+4]))
				}
			}
		}
		if next := order.Uint32(data[end : end+4]); next != 0 {
			queue = append(queue, next)
		}
	}
	return nil
}
