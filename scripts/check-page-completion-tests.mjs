import {readFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
const root=fileURLToPath(new URL('..',import.meta.url));
const sources=[
 'data/account_authoring_features_test.go','data/account_security_test.go','data/project_spending_test.go','data/page_completion_upgrade_test.go',
 'data/knowledge_meme_paging_test.go','data/workspace_completion_test.go','data/workspace_read_lists_test.go',
 'httpapi/account_authoring_features_test.go','httpapi/account_security_test.go','httpapi/knowledge_meme_paging_test.go',
 'httpapi/workspace_completion_test.go','harness/decision_safety_pg_test.go','harness/sovits_recovery_pg_test.go',
];
const required=sources.flatMap(file=>[...readFileSync(resolve(root,'backend/internal',file),'utf8').matchAll(/^func (Test\w+)\(t \*testing.T\)/gm)].map(match=>({name:match[1],pkg:'orafo/internal/'+file.split('/')[0]})));
if(required.length<30||new Set(required.map(row=>row.name)).size!==required.length)throw Error('Page completion test inventory is unexpectedly incomplete');
if(process.argv[2]==='--pattern'){console.log('^('+required.map(row=>row.name).join('|')+')$');}
else{
 if(!process.argv[2])throw Error('Pass Go -json evidence, or --pattern');
 const rows=readFileSync(resolve(process.argv[2]),'utf8').trim().split(/\r?\n/).filter(Boolean).map(line=>JSON.parse(line));
 const missing=required.filter(test=>!rows.some(row=>row.Package===test.pkg&&row.Test===test.name&&row.Action==='pass'));
 const skipped=rows.filter(row=>row.Action==='skip'),failed=rows.filter(row=>row.Action==='fail');
 if(missing.length||skipped.length||failed.length)throw Error(JSON.stringify({missing,skipped:skipped.map(row=>({pkg:row.Package,test:row.Test})),failed:failed.map(row=>({pkg:row.Package,test:row.Test}))}));
 console.log(JSON.stringify({requiredTopLevel:required.length,passedIncludingChildren:rows.filter(row=>row.Test&&row.Action==='pass').length,skipped:0,failed:0}));
}
