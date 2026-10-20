package assets

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"io"
	"orafo/internal/domain"
)

func recipeOrientationError() error {
	return domain.E("invalid_argument", "图片方向元数据损坏、含冲突或尚不支持；原件未被修改，请明确导出显示方向正确的图片后再选择")
}

// Read primary-raster metadata only. Do not rewrite pixels, metadata, or the
// original Asset's encoded dimensions. Canvas applies the retained JPEG EXIF.
func projectRecipeOrientation(input io.Reader, format string) (int, error) {
	r := bufio.NewReader(input)
	orientation, seen := 1, false
	if format == "png" {
		metadataBytes := uint64(8)
		sig := make([]byte, 8)
		if _, e := io.ReadFull(r, sig); e != nil || !bytes.Equal(sig, []byte("\x89PNG\r\n\x1a\n")) {
			return 0, recipeOrientationError()
		}
		for {
			var header [8]byte
			if _, e := io.ReadFull(r, header[:]); e != nil {
				return 0, recipeOrientationError()
			}
			size := binary.BigEndian.Uint32(header[:4])
			kind := string(header[4:])
			if kind == "IDAT" {
				// eXIf can follow the pixel chunks. Skip compressed bytes without
				// allocating them, but continue checking metadata through IEND.
				if _, e := io.CopyN(io.Discard, r, int64(size)+4); e != nil {
					return 0, recipeOrientationError()
				}
				continue
			}
			metadataBytes += uint64(size) + 12
			if metadataBytes > 4<<20 || (kind == "IEND" && size != 0) {
				return 0, recipeOrientationError()
			}
			b := make([]byte, int(size)+4)
			if _, e := io.ReadFull(r, b); e != nil {
				return 0, recipeOrientationError()
			}
			if kind == "IEND" {
				return orientation, nil
			}
			if kind == "eXIf" {
				if seen {
					return 0, recipeOrientationError()
				}
				seen = true
				h := crc32.NewIEEE()
				h.Write(header[4:])
				h.Write(b[:size])
				if h.Sum32() != binary.BigEndian.Uint32(b[size:]) {
					return 0, recipeOrientationError()
				}
				v, e := projectRecipeTIFFOrientation(b[:size])
				if e != nil || v != 1 {
					return 0, recipeOrientationError()
				}
			}
		}
	}
	if format != "jpeg" {
		return 0, recipeOrientationError()
	}
	r = bufio.NewReader(io.LimitReader(r, 4<<20))
	a, e := r.ReadByte()
	if e != nil || a != 0xff {
		return 0, recipeOrientationError()
	}
	b, e := r.ReadByte()
	if e != nil || b != 0xd8 {
		return 0, recipeOrientationError()
	}
	for {
		prefix, e := r.ReadByte()
		if e != nil || prefix != 0xff {
			return 0, recipeOrientationError()
		}
		marker, e := r.ReadByte()
		if e != nil {
			return 0, recipeOrientationError()
		}
		for marker == 0xff {
			marker, e = r.ReadByte()
			if e != nil {
				return 0, recipeOrientationError()
			}
		}
		if marker == 0xda || marker == 0xd9 {
			return orientation, nil
		}
		if marker == 1 || marker >= 0xd0 && marker <= 0xd7 {
			continue
		}
		if marker == 0 || marker == 0xd8 {
			return 0, recipeOrientationError()
		}
		var rawLength [2]byte
		if _, e = io.ReadFull(r, rawLength[:]); e != nil {
			return 0, recipeOrientationError()
		}
		length := int(binary.BigEndian.Uint16(rawLength[:]))
		if length < 2 {
			return 0, recipeOrientationError()
		}
		payload := make([]byte, length-2)
		if _, e = io.ReadFull(r, payload); e != nil {
			return 0, recipeOrientationError()
		}
		if marker != 0xe1 {
			continue
		}
		if bytes.HasPrefix(payload, []byte("Exif")) {
			if seen || len(payload) < 6 || !bytes.Equal(payload[:6], []byte("Exif\x00\x00")) {
				return 0, recipeOrientationError()
			}
			seen = true
			orientation, e = projectRecipeTIFFOrientation(payload[6:])
			if e != nil {
				return 0, e
			}
		} else if bytes.Contains(bytes.ToLower(payload), []byte("orientation")) {
			return 0, recipeOrientationError()
		}
	}
}

// IFD0 tag 0x0112 is the primary image direction. Thumbnail/IFD1 direction is
// not the primary raster's direction. Duplicate or malformed tags are rejected.
func projectRecipeTIFFOrientation(b []byte) (int, error) {
	if len(b) < 8 {
		return 0, recipeOrientationError()
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 0, recipeOrientationError()
	}
	if order.Uint16(b[2:4]) != 42 {
		return 0, recipeOrientationError()
	}
	off := uint64(order.Uint32(b[4:8]))
	if off < 8 || off+2 > uint64(len(b)) {
		return 0, recipeOrientationError()
	}
	n := uint64(order.Uint16(b[off : off+2]))
	end := off + 2 + n*12
	if end+4 > uint64(len(b)) {
		return 0, recipeOrientationError()
	}
	found, result := false, 1
	for i := off + 2; i < end; i += 12 {
		entry := b[i : i+12]
		if order.Uint16(entry[:2]) != 0x112 {
			continue
		}
		if found || order.Uint16(entry[2:4]) != 3 || order.Uint32(entry[4:8]) != 1 {
			return 0, recipeOrientationError()
		}
		found = true
		result = int(order.Uint16(entry[8:10]))
		if result < 1 || result > 8 {
			return 0, recipeOrientationError()
		}
	}
	return result, nil
}
