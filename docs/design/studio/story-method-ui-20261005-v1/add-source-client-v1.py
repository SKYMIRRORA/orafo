from pathlib import Path
r=Path(__file__).resolve().parents[2]/'.local/frontend-work-story-method-execution-20261005-v1/studio/src'
p=r/'StoryMethodModel.ts';s=p.read_text(encoding='utf-8')
changes=[
("export type StoryOperations={", "export type StoryOperations={\n source:{request:StoryTypes['StoryMethodSourceCaptureRequestV1'];receipt:StoryTypes['StoryMethodSourceReceiptV1']};"),
("export const storyProtocols={", "export const storyProtocols={\n source:['sources','sources','StoryMethodSourceCaptureRequestV1','StoryMethodSourceReceiptV1'],"),
("if(i.kind==='admission')return null", "if(i.kind==='admission'||i.kind==='source')return null"),
(" else{const a=actionOf(v);", " else if(v.kind==='source')check(v.request.sourceId===v.id&&v.request.branchId===s.branchId);\n else{const a=actionOf(v);"),
("storyIntent<K extends StoryOperation>","storyIntent<K extends Exclude<StoryOperation,'source'>>"),
("function canonicalRequest(i:StoryIntent)","export const storySourceIntent=(scope:StoryScope,invocationId:string,request:StoryOperations['source']['request'])=>readStoryIntent({schemaVersion:1,kind:'source',scope,invocationId,id:request.sourceId,request,state:'prepared'},scope)as StoryIntent<'source'>;\nfunction canonicalRequest(i:StoryIntent)"),
("check(same(r.scope,i.scope)&&r.invocationId===i.invocationId);", "check(same(r.scope,i.scope));if('invocationId'in r)check(r.invocationId===i.invocationId);if('sourceId'in r)check(r.sourceId===i.id);"),
(" if(i.kind==='admission'){const a=r", " if(i.kind==='source'){const a=r as StoryTypes['StoryMethodSourceReceiptV1'];check(a.state==='accepted'&&a.snapshot&&a.snapshotDigest===i.request.expectedSnapshotDigest&&same(a.snapshot.source,i.request.source))}\n if(i.kind==='admission'){const a=r"),
]
for a,b in changes:assert a in s,a;s=s.replace(a,b)
p.write_text(s,encoding='utf-8')
p=r/'StoryMethodClient.ts';s=p.read_text(encoding='utf-8')
for a,b in [
("type PreviewMap={","type PreviewMap={\n 'source-preview':[StoryTypes['StoryMethodSourcePreviewRequestV1'],StoryTypes['StoryMethodSourcePreviewV1']];"),
("const previewSchemas={preview:","const previewSchemas={'source-preview':['StoryMethodSourcePreviewRequestV1','StoryMethodSourcePreviewV1'],preview:"),
("i.kind==='admission'?base+'/admissions/'", "i.kind==='source'?base+'/sources/'+i.id:i.kind==='admission'?base+'/admissions/'")]:
 assert a in s,a;s=s.replace(a,b)
p.write_text(s,encoding='utf-8')
