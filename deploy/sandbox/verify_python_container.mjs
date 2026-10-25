// Explicit real-runtime verification of this task's owned Linux launcher.
// No model/provider configuration is loaded; stdout contains counts, not data.
import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {spawnSync} from 'node:child_process';

const container=process.argv[2]||'orafo-sandbox-python-20261021';
const output=path.resolve(process.argv[3]||'.local/sandbox-python-20261021');
const owner=process.argv[4]||'sandbox-python-20261021';
if(!['sandbox-python-20261021','sandbox-extended-20261021'].includes(owner))throw Error('unsupported launcher owner');
const inspect=spawnSync('docker',['inspect',container],{encoding:'utf8',maxBuffer:1<<20});
if(inspect.status!==0)throw Error('owned launcher unavailable');
const [identity]=JSON.parse(inspect.stdout);
if(identity.Config.Labels?.['orafo.owner']!==owner || identity.Config.Labels?.['orafo.role']!=='trusted-launcher-not-guest')throw Error('launcher ownership mismatch');
fs.mkdirSync(output,{recursive:true});
const startedAt=new Date().toISOString();
const r=spawnSync('docker',['exec',container,'env','ORAFO_PYTHON_SANDBOX_REAL_PROFILE=/python-profile.json','go','test','-count=1','-json','-run','Test(Real)?Python','./internal/sandbox'],{encoding:'utf8',maxBuffer:16<<20,timeout:240000});
const stamp=Date.now();
const log=`python-tests-${stamp}.jsonl`;
fs.writeFileSync(path.join(output,log),r.stdout||'');
if(r.stderr)fs.writeFileSync(path.join(output,`python-tests-${stamp}.stderr.log`),r.stderr);
const events=(r.stdout||'').split(/\r?\n/).filter(Boolean).map(line=>{try{return JSON.parse(line)}catch{return {}}});
const tests=events.filter(x=>x.Test&&['pass','fail','skip'].includes(x.Action));
const count=action=>tests.filter(x=>x.Action===action).length;
const top=action=>tests.filter(x=>x.Action===action&&!x.Test.includes('/')).length;
const summary={owner,containerId:identity.Id,imageId:identity.Image,startedAt,finishedAt:new Date().toISOString(),argv:['go','test','-count=1','-json','-run','Test(Real)?Python','./internal/sandbox'],exitCode:r.status,signal:r.signal,passed:count('pass'),failed:count('fail'),skipped:count('skip'),topPassed:top('pass'),topFailed:top('fail'),topSkipped:top('skip'),rawLog:log,rawSHA256:crypto.createHash('sha256').update(r.stdout||'').digest('hex'),realIsolationClaim:r.status===0&&count('fail')===0&&count('skip')===0&&tests.some(x=>x.Test==='TestRealPythonRunscSuccessAndIsolation'&&x.Action==='pass')};
fs.writeFileSync(path.join(output,`python-tests-${stamp}-summary.json`),JSON.stringify(summary,null,2)+'\n');
console.log(JSON.stringify(summary));
process.exitCode=summary.realIsolationClaim?0:1;
