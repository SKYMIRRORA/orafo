package media

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"strings"
)

func imageDirectionV3(path, mime string) error {
	if !strings.HasPrefix(mime, "image/") {
		return nil
	}
	bad := func() error {
		return planError("", "v3 仅支持可确认 identity 的图片方向；EXIF 旋转/镜像或损坏方向信息不受支持")
	}
	f, e := os.Open(path)
	if e != nil {
		return e
	}
	defer f.Close()
	if mime == "image/jpeg" {
		var marker [2]byte
		if _, e = io.ReadFull(f, marker[:]); e != nil || marker != [2]byte{255, 216} {
			return bad()
		}
		for n := 0; n < 1024; n++ {
			if _, e = io.ReadFull(f, marker[:]); e != nil || marker[0] != 255 {
				return bad()
			}
			if marker[1] == 218 || marker[1] == 217 {
				return nil
			}
			var size [2]byte
			if _, e = io.ReadFull(f, size[:]); e != nil {
				return bad()
			}
			length := int(binary.BigEndian.Uint16(size[:])) - 2
			if length < 0 {
				return bad()
			}
			if marker[1] == 225 {
				b := make([]byte, length)
				if _, e = io.ReadFull(f, b); e != nil {
					return bad()
				}
				if bytes.HasPrefix(b, []byte("Exif\x00\x00")) {
					if !identityTIFF(b[6:]) {
						return bad()
					}
				} else if bytes.Contains(bytes.ToLower(b), []byte("orientation")) {
					return bad()
				}
			} else if _, e = f.Seek(int64(length), io.SeekCurrent); e != nil {
				return bad()
			}
		}
		return bad()
	}
	if mime == "image/png" {
		var signature [8]byte
		if _, e = io.ReadFull(f, signature[:]); e != nil || !bytes.Equal(signature[:], []byte{137, 80, 78, 71, 13, 10, 26, 10}) {
			return bad()
		}
		for n := 0; n < 4096; n++ {
			var header [8]byte
			if _, e = io.ReadFull(f, header[:]); e != nil {
				return bad()
			}
			length := int64(binary.BigEndian.Uint32(header[:4]))
			kind := string(header[4:])
			if kind == "eXIf" {
				if length > 1<<20 {
					return bad()
				}
				b := make([]byte, length)
				if _, e = io.ReadFull(f, b); e != nil || !identityTIFF(b) {
					return bad()
				}
			} else {
				if _, e = f.Seek(length, io.SeekCurrent); e != nil {
					return bad()
				}
			}
			if _, e = f.Seek(4, io.SeekCurrent); e != nil {
				return bad()
			}
			if kind == "IEND" {
				return nil
			}
		}
	}
	return bad()
}

// Only IFD0 defines the primary raster's EXIF orientation. Reject malformed or
// duplicate orientation entries; missing orientation is the TIFF identity default.
func identityTIFF(b []byte) bool {
	if len(b) < 8 {
		return false
	}
	var order binary.ByteOrder
	switch string(b[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return false
	}
	if order.Uint16(b[2:4]) != 42 {
		return false
	}
	off := uint64(order.Uint32(b[4:8]))
	if off+2 > uint64(len(b)) {
		return false
	}
	count := uint64(order.Uint16(b[off : off+2]))
	if count > 512 || off+2+count*12+4 > uint64(len(b)) {
		return false
	}
	seen := false
	for i := uint64(0); i < count; i++ {
		entry := b[off+2+i*12 : off+2+(i+1)*12]
		if order.Uint16(entry[:2]) != 0x112 {
			continue
		}
		if seen || order.Uint16(entry[2:4]) != 3 || order.Uint32(entry[4:8]) != 1 || order.Uint16(entry[8:10]) != 1 {
			return false
		}
		seen = true
	}
	return true
}
