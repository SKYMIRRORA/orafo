//go:build linux

package sandbox

import (
	"context"
	"encoding/json"
	"testing"
)

func TestRealPythonCheckpointReadOnlyRestore(t *testing.T) {
	d := realPythonDriver(t)
	first := pythonRequest(t, `import json
open('/output/result.json','w').write('{"count":41}')
open('/output/result.txt','w').write('checkpoint original')
with open('/input/asset-00','rb') as f: data=f.read()
with open('/output/result.png','wb') as f:f.write(data)
`)
	first.OperationID = "workspace-checkpoint-first"
	first.Outputs = append(first.Outputs, PythonOutputSpec{Slot: "result-text", MediaType: "text/plain"}, PythonOutputSpec{Slot: "result-image", MediaType: "image/png"})
	out, e := d.Execute(context.Background(), first)
	if e != nil || out.State != "succeeded" || !out.Sealed || !out.TerminationProven {
		t.Fatal(out.State, out.ErrorCode, e)
	}
	second := pythonRequest(t, `import json,os,hashlib
with open('/input/manifest.json') as f:m=json.load(f)
assert len(m['contextFiles'])==3
for item in m['contextFiles']:
    with open(item['path'],'rb') as f: data=f.read()
    assert len(data)==item['bytes'] and hashlib.sha256(data).hexdigest()==item['sha256']
    try:
        with open(item['path'],'ab') as f:f.write(b'bad')
        raise AssertionError('checkpoint writable')
    except OSError:pass
with open('/input/workspace/result.json') as f:v=json.load(f)
with open('/input/workspace/result.txt') as f:assert f.read()=='checkpoint original'
with open('/input/workspace/result.png','rb') as f:assert f.read(8)==b'\x89PNG\r\n\x1a\n'
v['count']+=1
with open('/output/result.json','w') as f:json.dump(v,f)
`)
	second.OperationID = "workspace-checkpoint-second"
	for _, f := range out.Outputs {
		second.ContextFiles = append(second.ContextFiles, PythonContextFile{Slot: f.Slot, MediaType: f.MediaType, Data: append([]byte{}, f.Data...), SHA256: f.SHA256})
	}
	next, e := d.Execute(context.Background(), second)
	if e != nil || next.State != "succeeded" || !next.Sealed || !next.TerminationProven {
		t.Fatal(next.State, next.ErrorCode, e)
	}
	report, e := ValidatePythonOutputs(second, next.Report, next.Outputs)
	if e != nil || len(report.ContextInputs) != 3 {
		t.Fatal("trusted context report", e)
	}
	var result struct {
		Count int `json:"count"`
	}
	if json.Unmarshal(next.Outputs[0].Data, &result) != nil || result.Count != 42 {
		t.Fatal("checkpoint bytes not restored", string(next.Outputs[0].Data))
	}
	// A fresh run from the same immutable checkpoint starts from 41 again.
	second.OperationID = "workspace-checkpoint-restored"
	restored, e := d.Execute(context.Background(), second)
	if e != nil || restored.State != "succeeded" || string(restored.Outputs[0].Data) != string(next.Outputs[0].Data) {
		t.Fatal("restored base changed", restored.State, e)
	}
	second.OperationID = "workspace-checkpoint-tampered"
	second.ContextFiles[0].Data[0] ^= 1
	if _, e = d.Execute(context.Background(), second); e == nil {
		t.Fatal("tampered checkpoint reached guest")
	}
}
