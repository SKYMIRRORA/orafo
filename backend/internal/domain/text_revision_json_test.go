package domain

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestTextRevisionJSONRejectsInvalidUTF8AndDuplicates(t *testing.T) {
	valid := []byte(`{"target":{"kind":"entity-content","resourceId":"83bfb5f2-9f7d-4154-9bd8-e74662b5e9d9"},"expectedRevision":1,"beforeSHA256":"a","after":"hello"}`)
	cases := [][]byte{bytes.Replace(valid, []byte("hello"), []byte{0xff}, 1), bytes.Replace(valid, []byte(`"after":"hello"`), []byte(`"after":"hello","after":"other"`), 1)}
	for i, b := range cases {
		var edit TextRevisionEdit
		if json.Unmarshal(b, &edit) == nil {
			t.Fatalf("malformed raw JSON %d accepted", i)
		}
	}
	var edit TextRevisionEdit
	if e := json.Unmarshal(bytes.Replace(valid, []byte("hello"), nil, 1), &edit); e != nil || edit.After != "" {
		t.Fatal("explicit empty text must stay an intentional clear", e)
	}
}

func TestTextRevisionJSONEscapedUnicodeScalars(t *testing.T) {
	for _, tc := range []struct {
		value string
		valid bool
	}{
		{`"\ud800"`, false}, {`"\udc00"`, false}, {`"\ud800x"`, false}, {`"\ud800\u0041"`, false},
		{`"\ud83d\ude00"`, true}, {`"�"`, true}, {`"\ufffd"`, true}, {`"\\ud800"`, true},
	} {
		t.Run(tc.value, func(t *testing.T) {
			raw := []byte(`{"target":{"kind":"entity-content","resourceId":"83bfb5f2-9f7d-4154-9bd8-e74662b5e9d9"},"expectedRevision":1,"beforeSHA256":"a","after":` + tc.value + `}`)
			var edit TextRevisionEdit
			e := json.Unmarshal(raw, &edit)
			if (e == nil) != tc.valid {
				t.Fatalf("scalar accept=%v want %v: %v", e == nil, tc.valid, e)
			}
		})
	}
}
