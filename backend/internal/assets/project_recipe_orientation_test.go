package assets

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

func recipeJPEG(t *testing.T, orientation uint16) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 120, 80))
	for y := 0; y < 80; y++ {
		for x := 0; x < 120; x++ {
			if x < 60 {
				img.Set(x, y, color.RGBA{220, 20, 20, 255})
			} else {
				img.Set(x, y, color.RGBA{20, 40, 220, 255})
			}
		}
	}
	var b bytes.Buffer
	if e := jpeg.Encode(&b, img, &jpeg.Options{Quality: 95}); e != nil {
		t.Fatal(e)
	}
	tif := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	binary.LittleEndian.PutUint16(tif[18:20], orientation)
	payload := append([]byte("Exif\x00\x00"), tif...)
	segment := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:4], uint16(len(payload)+2))
	segment = append(segment, payload...)
	return append(append(append([]byte{}, b.Bytes()[:2]...), segment...), b.Bytes()[2:]...)
}
func TestProjectRecipeJPEGOrientationActualOriginals(t *testing.T) {
	for _, v := range []uint16{1, 2, 3, 4, 5, 6, 7, 8} {
		t.Run(strconv.Itoa(int(v)), func(t *testing.T) {
			raw := recipeJPEG(t, v)
			conf, e := jpeg.DecodeConfig(bytes.NewReader(raw))
			if e != nil || conf.Width != 120 || conf.Height != 80 {
				t.Fatal("invalid actual JPEG", e)
			}
			got, e := projectRecipeOrientation(bytes.NewReader(raw), "jpeg")
			if e != nil || got != int(v) {
				t.Fatal("wrong orientation", got, e)
			}
			if dir := os.Getenv("ORAFO_RECIPE_EVIDENCE_DIR"); dir != "" && (v == 1 || v == 6 || v == 8) {
				if e = os.MkdirAll(dir, 0700); e != nil {
					t.Fatal(e)
				}
				if e = os.WriteFile(filepath.Join(dir, "orientation-"+strconv.Itoa(int(v))+".jpg"), raw, 0600); e != nil {
					t.Fatal(e)
				}
			}
		})
	}
}
func TestProjectRecipeJPEGOrientationRejectsAmbiguity(t *testing.T) {
	for _, v := range []uint16{0, 9} {
		if _, e := projectRecipeOrientation(bytes.NewReader(recipeJPEG(t, v)), "jpeg"); e == nil {
			t.Fatal("invalid direction accepted")
		}
	}
	b := recipeJPEG(t, 6)
	length := int(binary.BigEndian.Uint16(b[4:6]))
	duplicate := append(append(append([]byte{}, b[:length+4]...), b[2:length+4]...), b[length+4:]...)
	if _, e := projectRecipeOrientation(bytes.NewReader(duplicate), "jpeg"); e == nil {
		t.Fatal("duplicate EXIF accepted")
	}
	for _, b := range [][]byte{[]byte("bad"), {0xff, 0xd8, 0xff, 0xe1, 0, 1}, {'I', 'I', 42, 0, 255, 255, 255, 255}} {
		if _, e := projectRecipeOrientation(bytes.NewReader(b), "jpeg"); e == nil {
			t.Fatal("malformed JPEG accepted")
		}
	}
}

func TestProjectRecipePNGDirectionBeforeAndAfterPixels(t *testing.T) {
	var original bytes.Buffer
	if e := png.Encode(&original, image.NewRGBA(image.Rect(0, 0, 12, 8))); e != nil {
		t.Fatal(e)
	}
	for _, afterPixels := range []bool{false, true} {
		for _, direction := range []uint16{1, 6} {
			tif := []byte{'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0}
			binary.LittleEndian.PutUint16(tif[18:20], direction)
			chunk := make([]byte, len(tif)+12)
			binary.BigEndian.PutUint32(chunk[:4], uint32(len(tif)))
			copy(chunk[4:8], "eXIf")
			copy(chunk[8:], tif)
			binary.BigEndian.PutUint32(chunk[len(chunk)-4:], crc32.ChecksumIEEE(chunk[4:len(chunk)-4]))
			position := 8 + 25 // after IHDR
			if afterPixels {
				position = original.Len() - 12
			}
			raw := append(append(append([]byte{}, original.Bytes()[:position]...), chunk...), original.Bytes()[position:]...)
			if _, e := png.Decode(bytes.NewReader(raw)); e != nil {
				t.Fatal("not a real valid PNG", e)
			}
			got, e := projectRecipeOrientation(bytes.NewReader(raw), "png")
			if direction == 1 && (e != nil || got != 1) {
				t.Fatal("normal PNG rejected", afterPixels, e)
			}
			if direction == 6 && e == nil {
				t.Fatal("unverified PNG direction accepted", afterPixels)
			}
		}
	}
}
