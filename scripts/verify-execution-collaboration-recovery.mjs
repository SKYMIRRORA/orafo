import assert from 'node:assert/strict';
import {randomUUID,createHash} from 'node:crypto';
import {readFileSync,writeFileSync,mkdirSync,existsSync,renameSync,realpathSync,lstatSync} from 'node:fs';
import {spawnSync} from 'node:child_process';
import path from 'node:path';
import {executionTestConfig as c,executionDocker} from './execution-workbench-test-env.mjs';

// Fault-inject only the owned temporary worker. The independent Python runner,
// browser, PG, API and shared services remain running. The exact original
// operation spool is preserved in a private backup, proving DB-only recovery.
const seed=JSON.parse(readFileSync(path.join(c.directory,'fixture-private.json'),'utf8'));
const directory=path.join(c.root,'evidence/execution-collaboration-recovery-20261022');mkdirSync(directory,{recursive:true});
const summary={at:new Date().toISOString(),status:'running',paidProviderCalls:0,fixtureModel:true,checks:[],requests:[]};let phase='preflight';
const resumeFlag=process.argv.indexOf('--resume-plan'),resumeID=resumeFlag>=0?process.argv[resumeFlag+1]:'';if(resumeID)assert.match(resumeID,/^[0-9a-f-]{36}$/i);
const delay=ms=>new Promise(r=>setTimeout(r,ms)),sql=q=>executionDocker(['exec',c.container,'psql','-U',c.databaseUser,'-d',c.database,'-At','-c',q]);
async function api(route,{method='GET',body,expected=[200]}={}){const response=await fetch(`http://127.0.0.1:${c.apiPort}/api/v1${route}`,{method,headers:{Origin:`http://localhost:${c.webPort}`,Cookie:seed.cookie,'X-CSRF-Token':seed.csrf,...(body===undefined?{}:{'Content-Type':'application/json'})},body:body===undefined?undefined:JSON.stringify(body),signal:AbortSignal.timeout(15000)});summary.requests.push({route,method,status:response.status});const value=await response.json();if(!expected.includes(response.status))throw Error(`${method} ${route}: HTTP${response.status} ${value?.error?.code??''}`);return value}
const detail=id=>api(`/runtime/collaborations/plans/${id}`);
async function until(label,read,ms=150000){const end=Date.now()+ms;while(Date.now()<end){const result=await read();if(result)return result;await delay(300)}throw Error(`${label}: deadline, keep original IDs`)}
async function planInput(plan,kind){return api(`/runtime/collaborations/plans/${plan.id}/inputs`,{method:'POST',expected:[202],body:{messageId:randomUUID(),kind,expectedPlanRevision:plan.revision,expectedTaskRevisions:Object.fromEntries(plan.tasks.map(t=>[t.id,t.revision])),taskIds:[]}})}
try{
 assert.equal(executionDocker(['inspect',c.workerContainer,'--format',`{{index .Config.Labels "${c.owner}"}}`]),c.ownerId);const workerID=executionDocker(['inspect',c.workerContainer,'--format','{{.Id}}']);summary.workerContainerID=workerID;
 let plan,d,childID,roleID,operationID,spool;
 if(resumeID){
  d=await detail(resumeID);plan=d.plan;const receipt=d.toolReceipts.find(x=>x.name==='python.execute.approved'&&x.childRunId);assert.ok(receipt,'original tool receipt required');childID=receipt.childRunId;roleID=receipt.runId;const child=await api(`/runtime/runs/${childID}`);operationID=child.sandboxInspection.operationId;spool=path.resolve(c.directory,'assets','runtime-spool',`${roleID}-step-0001.json`);assert.equal(existsSync(spool),false);summary.planID=plan.id;summary.continuesOriginalRecovery=true;summary.original={roleRunID:roleID,pythonChildRunID:childID,pythonOperationID:operationID};summary.checks.push('continue only the prior fault-injected plan and original child; no new admission, worker restart or model identity');
 }else{
 const request={commandId:randomUUID(),projectId:seed.projectId,branchId:seed.branchId,targetObjectId:seed.targetObjectId,expectedObjectRevision:1,goal:'真实隔离工人重启后，仅恢复原模型响应、原Python子Run和原操作；本地协议夹具不代表内容质量。',urls:seed.urls,python:{...seed.python,code:'import time\ntime.sleep(15)\n'+seed.python.code},limits:{maxConcurrent:1,maxModelCalls:12,maxTotalTokens:1048576,maxOutputTokensPerCall:512,maxStepsPerRole:4,maxContextBytes:65536,maxToolCallsPerRole:8,maxDurationSeconds:600}};
 const prepared=await api('/runtime/collaborations/prepare',{method:'POST',body:request});const admission={commandId:randomUUID(),prepareCommandId:prepared.commandId,expectedInputDigest:prepared.inputDigest,expectedQuoteDigest:prepared.quote.digest,approveMaxCredits:prepared.quote.maxCredits};plan=await api('/runtime/collaborations/admit',{method:'POST',body:admission,expected:[202]});summary.planID=plan.id;
 phase='wait real Python child after durable model response';
 d=await until('actual original Python in flight',async()=>{const d=await detail(plan.id);const receipt=d.toolReceipts.find(x=>x.name==='python.execute.approved'&&x.childRunId);if(!receipt)return null;const child=await api(`/runtime/runs/${receipt.childRunId}`);if(child.state!=='running')return null;const role=d.plan.tasks.find(t=>t.runId===receipt.runId);const status=sql(`SELECT status FROM runtime_attempts WHERE run_id='${role.runId}' AND step=1`);if(status!=='response_received')return null;childID=child.id;roleID=role.runId;operationID=child.sandboxInspection.operationId;return d});
 const beforeCalls=d.budget.usedCalls;assert.equal(beforeCalls,3);summary.original={roleRunID:roleID,pythonChildRunID:childID,pythonOperationID:operationID,modelCallsBeforeRestart:beforeCalls};
	phase='preserve exact original operation spool before DB-only recovery';
	const operation=`${roleID}-step-0001`,ownedRoot=realpathSync(c.directory),backupDir=path.resolve(c.directory,'recovery-spool-backups'),backup=path.join(backupDir,`${plan.id}-${operation}.json`);spool=path.resolve(c.directory,'assets','runtime-spool',`${operation}.json`);
	assert.ok(spool.startsWith(ownedRoot+path.sep)&&backup.startsWith(ownedRoot+path.sep),'exact paths must stay inside this task local directory');
	if(existsSync(spool)){assert.equal(lstatSync(spool).isSymbolicLink(),false);const bytes=readFileSync(spool);mkdirSync(backupDir,{recursive:true});assert.equal(existsSync(backup),false);renameSync(spool,backup);if(process.platform==='win32'){const result=spawnSync('icacls',[backup,'/inheritance:r','/grant:r',`${process.env.USERDOMAIN}\\${process.env.USERNAME}:(F)`,'SYSTEM:(F)'],{windowsHide:true});assert.equal(result.status,0,'private backup ACL');}summary.spoolBackup={operation,sha256:createHash('sha256').update(bytes).digest('hex'),backupPath:backup};}else{summary.spoolBackup={operation,alreadyAbsent:true};}
	assert.equal(existsSync(spool),false);
 phase='restart only owned worker while child is running';executionDocker(['restart','--time','1',c.workerContainer],20000);assert.equal(executionDocker(['inspect',c.workerContainer,'--format','{{.Id}}']),workerID);summary.checks.push('owned worker restarted with same container identity; API, PG and independent runners preserved');
 }
 phase='recover original workflow and DB model reply';let lastPlanResumeAt=0;const childResumed=new Set();
 d=await until('original three-role chain after worker restart',async()=>{
  const d=await detail(plan.id);const child=await api(`/runtime/runs/${childID}`);assert.equal(child.sandboxInspection.operationId,operationID);
  if(['interrupted','waiting_input','paused'].includes(child.state)&&!childResumed.has(child.planRevision)){const messageId=randomUUID();await api(`/runtime/runs/${childID}/inputs`,{method:'POST',expected:[202],body:{messageId,kind:'resume',expectedPlanRevision:child.planRevision}});childResumed.add(child.planRevision)}
  for(const task of d.plan.tasks){if(task.state==='running'){const run=await api(`/runtime/runs/${task.runId}`);if(['interrupted','waiting_input','paused'].includes(run.state)&&Date.now()-lastPlanResumeAt>2000){await planInput(d.plan,'resume');lastPlanResumeAt=Date.now();return null}}if(['failed','blocked'].includes(task.state))throw Error(`original task ${task.spec.roleId} ${task.state}: ${task.reason}`)}
  return d.plan.tasks.every(t=>t.state==='delivered')?d:null;
 },360000);
 assert.equal(d.plan.tasks.find(t=>t.spec.roleId==='analyst').runId,roleID);assert.equal(d.toolReceipts.find(r=>r.name==='python.execute.approved').childRunId,childID);assert.equal(d.budget.usedCalls,6);assert.equal(sql(`SELECT dispatch_count FROM sandbox_inspections WHERE run_id='${childID}'`),'1');assert.equal(sql(`SELECT count(*) FROM runtime_attempts WHERE run_id='${roleID}'`),'2');assert.equal(sql(`SELECT count(*) FROM collaboration_tool_admission_outbox WHERE child_run_id='${childID}'`),'1');assert.equal(sql(`SELECT count(*) FROM runtime_attempts WHERE run_id='${roleID}' AND status IN('dispatching','accepted_pending','unknown_outcome')`),'0');
	assert.equal(existsSync(spool),false,'original model response recovered without restoring its spool');plan=await planInput(d.plan,'finish');assert.equal(plan.state,'succeeded');summary.checks.push('same role Run, model operation and Python child recovered from PostgreSQL response_received with original spool privately backed up; exactly six total model requests and one Python dispatch');summary.checks.push('three candidates delivered and explicit candidate-only finish succeeded');summary.status='passed';
}catch(error){summary.status='failed';summary.phase=phase;summary.error=error.message;process.exitCode=1}finally{writeFileSync(path.join(directory,`summary-${Date.now()}.json`),JSON.stringify(summary,null,2));console.log(JSON.stringify({status:summary.status,planID:summary.planID,phase:summary.phase,checks:summary.checks,error:summary.error}))}
