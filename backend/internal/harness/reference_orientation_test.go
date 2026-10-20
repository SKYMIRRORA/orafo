package harness

import (
	"bytes"
	"encoding/binary"
	"image"
	"os"
	"testing"
)

// Optional original-file smoke check. No image binary or credential is embedded
// in the test repository; normal unit coverage uses constructed small EXIF.
func TestReferenceOriginalJPEGOrientationSmoke(t *testing.T) {
	path := os.Getenv("ORAFO_TEST_REFERENCE_JPEG")
	if path == "" {
		t.Skip("set ORAFO_TEST_REFERENCE_JPEG for an authorized original-file check")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || format != "jpeg" {
		t.Fatal("expected a decodable JPEG original", err)
	}
	ref := FrozenReferenceInput{Role: "firstFrame", MIME: "image/jpeg", Width: cfg.Width, Height: cfg.Height, Size: int64(len(raw)), SHA256: imageHash(raw)}
	out, err := BuildReferenceFragments("video", "MiniMax-H3", []FrozenReferenceInput{ref}, raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Input.Data, raw) || out.SourceMap[0].SHA256 != imageHash(raw) {
		t.Fatal("original bytes/hash changed")
	}
}

func referenceEXIFTIFF(order binary.ByteOrder, orientation *uint16) []byte {
	count := 0
	if orientation != nil {
		count = 1
	}
	b := make([]byte, 8+2+count*12+4)
	copy(b, "II")
	if order == binary.BigEndian {
		copy(b, "MM")
	}
	order.PutUint16(b[2:4], 42)
	order.PutUint32(b[4:8], 8)
	order.PutUint16(b[8:10], uint16(count))
	if orientation != nil {
		order.PutUint16(b[10:12], 0x112)
		order.PutUint16(b[12:14], 3)
		order.PutUint32(b[14:18], 1)
		order.PutUint16(b[18:20], *orientation)
	}
	return b
}

func referenceJPEGWithTIFF(raw, tiff []byte) []byte {
	segment := []byte{0xff, 0xe1, 0, 0, 'E', 'x', 'i', 'f', 0, 0}
	binary.BigEndian.PutUint16(segment[2:4], uint16(8+len(tiff)))
	segment = append(segment, tiff...)
	return append(append(append([]byte{}, raw[:2]...), segment...), raw[2:]...)
}

func TestReferenceJPEGEXIFReadOnlyNormalAndAbsentOrientation(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		for _, present := range []bool{false, true} {
			orientation := uint16(1)
			var pointer *uint16
			if present {
				pointer = &orientation
			}
			ref, raw := referenceFixture(t, "image/jpeg")
			raw = referenceJPEGWithTIFF(raw, referenceEXIFTIFF(order, pointer))
			ref.Size, ref.SHA256 = int64(len(raw)), imageHash(raw)
			out, err := BuildReferenceFragments("image", "image-01", []FrozenReferenceInput{ref}, raw)
			if err != nil {
				t.Fatal(order, present, err)
			}
			if !bytes.Equal(out.Input.Data, raw) || out.SourceMap[0].SHA256 != imageHash(raw) {
				t.Fatal("EXIF acceptance must preserve exact original bytes/hash")
			}
		}
	}
}

func TestReferenceJPEGEXIFRejectsRotationAndCorruptOffsets(t *testing.T) {
	one := uint16(1)
	valid := referenceEXIFTIFF(binary.LittleEndian, &one)
	for _, tc := range []struct {
		name string
		edit func([]byte) []byte
	}{
		{"rotated", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[18:20], 6); return b }},
		{"mirrored", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[18:20], 2); return b }},
		{"invalid-zero", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[18:20], 0); return b }},
		{"invalid-type", func(b []byte) []byte { binary.LittleEndian.PutUint16(b[12:14], 4); return b }},
		{"invalid-count", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[14:18], 2); return b }},
		{"truncated-header", func(b []byte) []byte { return b[:7] }},
		{"bad-magic", func(b []byte) []byte { b[2] = 43; return b }},
		{"ifd-outside", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[4:8], 0xfffffff0); return b }},
		{"truncated-ifd", func(b []byte) []byte { return b[:len(b)-1] }},
		{"ifd-cycle", func(b []byte) []byte { binary.LittleEndian.PutUint32(b[len(b)-4:], 8); return b }},
		{"value-outside", func(b []byte) []byte {
			binary.LittleEndian.PutUint16(b[10:12], 0x10e)
			binary.LittleEndian.PutUint16(b[12:14], 2)
			binary.LittleEndian.PutUint32(b[14:18], 100)
			binary.LittleEndian.PutUint32(b[18:22], 0xfffffffe)
			return b
		}},
		{"subifd-outside", func(b []byte) []byte {
			binary.LittleEndian.PutUint16(b[10:12], 0x8769)
			binary.LittleEndian.PutUint16(b[12:14], 4)
			binary.LittleEndian.PutUint32(b[18:22], 0xfffffff0)
			return b
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, raw := referenceFixture(t, "image/jpeg")
			raw = referenceJPEGWithTIFF(raw, tc.edit(bytes.Clone(valid)))
			referenceErrorCode(t, validateReferenceJPEGOrientation(raw), "REFERENCE_ORIENTATION_UNVERIFIED")
		})
	}
}

func TestReferenceJPEGEXIFNestedIFDAndNonEXIFAPP1(t *testing.T) {
	one := uint16(1)
	tiff := referenceEXIFTIFF(binary.LittleEndian, &one)
	binary.LittleEndian.PutUint16(tiff[10:12], 0x8769)
	binary.LittleEndian.PutUint16(tiff[12:14], 4)
	binary.LittleEndian.PutUint32(tiff[18:22], uint32(len(tiff)))
	// A real pointed IFD without orientation is valid.
	tiff = append(tiff, 0, 0, 0, 0, 0, 0)
	_, raw := referenceFixture(t, "image/jpeg")
	if err := validateReferenceJPEGOrientation(referenceJPEGWithTIFF(raw, tiff)); err != nil {
		t.Fatal(err)
	}
	// XMP text containing an Exif string is not an EXIF APP1 segment.
	marker := []byte{0xff, 0xe1, 0, 14, 'X', 'M', 'P', ':', 'E', 'x', 'i', 'f', 0, 0, 'x', 'x'}
	withXMP := append(append(append([]byte{}, raw[:2]...), marker...), raw[2:]...)
	if err := validateReferenceJPEGOrientation(withXMP); err != nil {
		t.Fatal(err)
	}
}
