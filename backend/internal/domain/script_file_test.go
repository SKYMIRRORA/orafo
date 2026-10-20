package domain

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestScriptFileStrictBytesStablePreviewAndRaw(t *testing.T) {
	text := ".EXT. 河岸 - 清晨 #12B#\r\n\r\n@阿岚\r\n(轻声)\r\n🙂交钥匙，天亮前回来。\r\n\r\n# 未分类备注\r\n\r\n双人对白 ^ 暂不推断"
	body := append([]byte{0xef, 0xbb, 0xbf}, []byte(text)...)
	id := ID()
	a, e := DecodeScriptFile(body, "河岸.fountain", id)
	if e != nil {
		t.Fatal(e)
	}
	b, e := DecodeScriptFile(body, "河岸.fountain", id)
	if e != nil || !reflect.DeepEqual(a, b) {
		t.Fatal("unstable preview", e)
	}
	if a.Source.Size != int64(len(body)) || a.Source.SHA256 != ScriptHash(string(body)) || !a.Source.BOM || a.Text != text || a.RawBlocks != 2 {
		t.Fatalf("source loss %+v", a)
	}
	if a.Document.Blocks[0].Text != "EXT. 河岸 - 清晨" || a.Document.Scenes[0].Number != "12B" || a.Document.Blocks[3].Text != "🙂交钥匙，天亮前回来。" || a.Document.Blocks[4].Text != "# 未分类备注" {
		t.Fatalf("invented text %+v", a.Document)
	}
	for _, raw := range [][]byte{{0xff, 0xfe, 'a', 0}, {0xc0, 0xaf}, {'a', 0, 'b'}, bytes.Repeat([]byte{'a'}, ScriptFileMaxBytes+1)} {
		if _, e = DecodeScriptFile(raw, "bad.txt", ID()); e == nil {
			t.Fatal("invalid accepted")
		}
	}
	if _, e = DecodeScriptFile([]byte("a"), "a.fdx", ID()); e == nil {
		t.Fatal("FDX accepted")
	}
	literal := "中文🙂\r\n\r\n  原文\r\n"
	plain, e := DecodeScriptFile([]byte(literal), "a.txt", ID())
	if e != nil || plain.Text != literal || plain.Document.Blocks[1].Text != "  原文\n" {
		t.Fatal("raw text changed", e, plain)
	}
}

func TestScriptFountainExportEscapesReadbackAndRefusals(t *testing.T) {
	p, e := DecodeScriptFile([]byte(".EXT. 河岸 - 清晨 #2A#\n\n!literal * _ \\\n下一行\n\n@阿岚\n(轻声)\n🙂交钥匙。\n\n>切至远景\n"), "a.fountain", ID())
	if e != nil {
		t.Fatal(e)
	}
	ex := ExportScriptFountain(p.Document)
	if !ex.CanExport {
		t.Fatalf("%+v", ex.Issues)
	}
	if !strings.Contains(ex.Text, `\*`) || !strings.Contains(ex.Text, `\_`) {
		t.Fatal("literal emphasis not escaped")
	}
	back, e := DecodeScriptFile([]byte(ex.Text), "roundtrip.fountain", ID())
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Document.Blocks) != len(back.Document.Blocks) {
		t.Fatalf("blocks %d %d", len(p.Document.Blocks), len(back.Document.Blocks))
	}
	for i, b := range p.Document.Blocks {
		got := back.Document.Blocks[i]
		if b.Text != got.Text || b.Kind != got.Kind {
			t.Fatalf("roundtrip %d %+v %+v", i, b, got)
		}
	}
	if back.Document.Scenes[0].Number != "2A" {
		t.Fatal("scene number lost")
	}
	d := ParseScript("原文待分类", false)
	ex = ExportScriptFountain(d)
	if !ex.CanExport || len(ex.Issues) != 1 || ex.Issues[0].Blocking {
		t.Fatal("raw downgrade must be explicit warning")
	}
	d.Blocks[0].Kind = "dialogue"
	if ExportScriptFountain(d).CanExport {
		t.Fatal("orphan dialogue accepted")
	}
	d.Blocks[0].Kind = "raw"
	d.Blocks[0].Text = "注释 [[秘密]] 不能吞"
	if ExportScriptFountain(d).CanExport {
		t.Fatal("notes silently swallowed")
	}
}
