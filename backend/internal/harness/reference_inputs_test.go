package harness

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

func referenceFixture(t *testing.T, mime string) (FrozenReferenceInput, []byte) {
	t.Helper()
	pixels := image.NewNRGBA(image.Rect(0, 0, 256, 256))
	pixels.SetNRGBA(17, 28, color.NRGBA{R: 200, G: 42, B: 63, A: 255})
	var buf bytes.Buffer
	var err error
	if mime == "image/png" {
		err = png.Encode(&buf, pixels)
	} else {
		err = jpeg.Encode(&buf, pixels, nil)
	}
	if err != nil {
		t.Fatal(err)
	}
	b := buf.Bytes()
	return FrozenReferenceInput{BindingID: "binding", BindingRevision: 3, Role: "identity", VersionPolicy: "fixed", SourceEntityID: "source", SourceEntityRevision: 7, TakeID: "take", TakeRevision: 2, AssetID: "asset", SHA256: imageHash(b), MIME: mime, Size: int64(len(b)), Width: 256, Height: 256, ProviderPath: "subject_reference[0].image_file"}, b
}
func referenceErrorCode(t *testing.T, err error, want string) {
	t.Helper()
	var got *RuntimeError
	if !errors.As(err, &got) || got.Code != want {
		t.Fatalf("error=%v want %s", err, want)
	}
}
func TestReferenceSubjectWireContractAndPublicRedaction(t *testing.T) {
	for _, mime := range []string{"image/png", "image/jpeg"} {
		t.Run(mime, func(t *testing.T) {
			ref, raw := referenceFixture(t, mime)
			prepared, err := BuildReferenceFragments("image", "image-01", []FrozenReferenceInput{ref}, raw)
			if err != nil {
				t.Fatal(err)
			}
			if len(prepared.SubjectReference) != 1 || prepared.SubjectReference[0]["type"] != "character" || len(prepared.VideoContent) != 0 {
				t.Fatal("wrong modality/role")
			}
			uri := prepared.SubjectReference[0]["image_file"]
			prefix := "data:" + mime + ";base64,"
			if !strings.HasPrefix(uri, prefix) {
				t.Fatal("wrong MIME prefix")
			}
			decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, prefix))
			if err != nil || !bytes.Equal(decoded, raw) {
				t.Fatal("reference original was transformed")
			}
			public, _ := json.Marshal(prepared)
			var envelope map[string]any
			if err := json.Unmarshal(public, &envelope); err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(public, []byte("data:")) || envelope["SubjectReference"] != nil || envelope["VideoContent"] != nil {
				t.Fatal("binary provider fragment leaked")
			}
			if prepared.SourceMap[0].SHA256 != ref.SHA256 {
				t.Fatal("source evidence missing")
			}
		})
	}
}
func TestReferenceFirstFrameWireContract(t *testing.T) {
	ref, raw := referenceFixture(t, "image/png")
	ref.Role = "firstFrame"
	ref.ProviderPath = "content[1].image_url.url"
	for _, model := range []string{"MiniMax-H3", "MiniMax-H3-Max"} {
		out, err := BuildReferenceFragments("video", model, []FrozenReferenceInput{ref}, raw)
		if err != nil {
			t.Fatal(err)
		}
		if out.Ratio != "adaptive" || len(out.SubjectReference) != 0 || len(out.VideoContent) != 1 {
			t.Fatal("first frame ratio/count incorrect")
		}
		item := out.VideoContent[0]
		if item["type"] != "image_url" || item["role"] != "first_frame" {
			t.Fatal("wrong provider role")
		}
		if _, ok := item["generate_audio"]; ok {
			t.Fatal("unsupported audio flag")
		}
	}
}
func TestReferenceRejectsUnsupportedAndCorruptedSources(t *testing.T) {
	ref, raw := referenceFixture(t, "image/png")
	cases := []struct {
		name, modality, model, code string
		mutate                      func(*FrozenReferenceInput)
		bytes                       []byte
	}{
		{"product", "image", "image-01", "CONTROL_UNSUPPORTED", func(r *FrozenReferenceInput) { r.Role = "product" }, raw},
		{"style", "image", "image-01", "CONTROL_UNSUPPORTED", func(r *FrozenReferenceInput) { r.Role = "style" }, raw},
		{"image-live-unimplemented", "image", "image-01-live", "CONTROL_UNSUPPORTED", nil, raw},
		{"last-frame-unimplemented", "video", "MiniMax-H3", "CONTROL_UNSUPPORTED", func(r *FrozenReferenceInput) { r.Role = "lastFrame" }, raw},
		{"webp-unimplemented", "image", "image-01", "REFERENCE_FORMAT_UNSUPPORTED", func(r *FrozenReferenceInput) { r.MIME = "image/webp" }, raw},
		{"wrong-hash", "image", "image-01", "REFERENCE_SOURCE_CORRUPT", func(r *FrozenReferenceInput) { r.SHA256 = "tampered" }, raw},
		{"wrong-width", "image", "image-01", "REFERENCE_SOURCE_CORRUPT", func(r *FrozenReferenceInput) { r.Width = 257 }, raw},
		{"wrong-size", "image", "image-01", "REFERENCE_SOURCE_CORRUPT", func(r *FrozenReferenceInput) { r.Size++ }, raw},
		{"fake-png", "image", "image-01", "REFERENCE_SOURCE_CORRUPT", func(r *FrozenReferenceInput) { r.Size = 3; r.SHA256 = imageHash([]byte("bad")) }, []byte("bad")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := ref
			if tc.mutate != nil {
				tc.mutate(&r)
			}
			_, err := BuildReferenceFragments(tc.modality, tc.model, []FrozenReferenceInput{r}, tc.bytes)
			referenceErrorCode(t, err, tc.code)
		})
	}
	_, err := BuildReferenceFragments("image", "image-01", []FrozenReferenceInput{ref, ref}, raw)
	referenceErrorCode(t, err, "REFERENCE_COUNT_UNSUPPORTED")
}
func TestReferenceProviderLimitBoundaries(t *testing.T) {
	ref, _ := referenceFixture(t, "image/png")
	ref.Size = 9_999_999
	if err := referenceContract("image", "image-01", ref); err != nil {
		t.Fatal(err)
	}
	ref.Size = 10_000_000
	referenceErrorCode(t, referenceContract("image", "image-01", ref), "REFERENCE_IMAGE_TOO_LARGE")
	ref.Role = "firstFrame"
	ref.Size = 30_000_000
	ref.Width = 640
	ref.Height = 256
	if err := referenceContract("video", "MiniMax-H3", ref); err != nil {
		t.Fatal(err)
	}
	ref.Width = 256
	ref.Height = 640
	if err := referenceContract("video", "MiniMax-H3", ref); err != nil {
		t.Fatal(err)
	}
	for _, dims := range [][2]int{{255, 640}, {256, 641}, {641, 256}, {5761, 3000}} {
		r := ref
		r.Width, r.Height = dims[0], dims[1]
		referenceErrorCode(t, referenceContract("video", "MiniMax-H3", r), "REFERENCE_IMAGE_LIMIT")
	}
	ref.Size++
	referenceErrorCode(t, referenceContract("video", "MiniMax-H3", ref), "REFERENCE_IMAGE_LIMIT")
}
func TestReferenceJPEGEXIFCannotSilentlyChangeOrientation(t *testing.T) {
	ref, raw := referenceFixture(t, "image/jpeg")
	// Valid APP1 payload with EXIF marker inserted after JPEG SOI. No orientation
	// interpretation is silently invented by the reference preparer.
	app1 := []byte{0xff, 0xe1, 0, 8, 'E', 'x', 'i', 'f', 0, 0}
	raw = append(append(append([]byte{}, raw[:2]...), app1...), raw[2:]...)
	ref.Size = int64(len(raw))
	ref.SHA256 = imageHash(raw)
	_, err := BuildReferenceFragments("image", "image-01", []FrozenReferenceInput{ref}, raw)
	referenceErrorCode(t, err, "REFERENCE_ORIENTATION_UNVERIFIED")
}
