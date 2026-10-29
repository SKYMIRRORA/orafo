import {createServer} from 'node:http';
import {readFile,writeFile,mkdir} from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawn} from 'node:child_process';
const root=fileURLToPath(new URL('..',import.meta.url));
const dist=path.resolve(process.env.ORAFO_MESSAGE_PAGINATION_DIST??path.join(root,'.local/message-pagination/build'));
const fixture=path.resolve(process.env.ORAFO_MESSAGE_PAGINATION_FIXTURE_DIR??path.join(root,'.local/message-pagination/runtime-'+Date.now()));
const relative=path.relative(path.join(root,'.local'),fixture);
if(!relative||relative==='..'||relative.startsWith('..'+path.sep)||path.isAbsolute(relative))throw new Error('Fixture state must stay in checkout .local');
if(!process.env.ORAFO_TEST_DATABASE_URL)throw new Error('Explicit owned isolated PostgreSQL URL is required');
await mkdir(fixture,{recursive:true});await readFile(path.join(dist,'e2e/message-pagination.html'));
const go=process.env.ORAFO_GO??(process.platform==='win32'?'C:/Users/qianye/.workbuddy/binaries/go/go/bin/go.exe':'go');
const child=spawn(go,['test','./internal/httpapi','-run','^TestPlatformMessagePaginationBrowserFixturePG$','-count=1','-timeout=9m'],{cwd:path.join(root,'backend'),env:{...process.env,ORAFO_MESSAGE_PAGINATION_FIXTURE_DIR:fixture},stdio:['ignore','pipe','pipe'],windowsHide:true});
let log='';child.stdout.on('data',b=>{log+=b;});child.stderr.on('data',b=>{log+=b;});
let exited=false;child.once('exit',()=>{exited=true;void writeFile(path.join(fixture,'go.log'),log);});
let runtime;
for(let i=0;i<300;i++){try{runtime=JSON.parse(await readFile(path.join(fixture,'runtime.json'),'utf8'));break;}catch{}if(exited)throw new Error('Owned Go fixture failed: '+log);await new Promise(r=>setTimeout(r,100));}
if(!runtime)throw new Error('Owned Go fixture did not become ready');
const types={'.html':'text/html; charset=utf-8','.js':'text/javascript; charset=utf-8','.css':'text/css; charset=utf-8','.woff2':'font/woff2'};
const server=createServer(async(req,res)=>{try{
 const url=new URL(req.url,'http://127.0.0.1:5446');
 if(req.method==='GET'&&url.pathname==='/__ready'){res.writeHead(200).end('ready');return;}
 if(req.method==='POST'&&url.pathname==='/__fixture/stop'){await close();res.writeHead(200).end('stopped');return;}
 const actor=/^\/__fixture\/select\/([AB])$/.exec(url.pathname)?.[1];
 if(actor&&req.method==='GET'){
  const cookie='orafo_session='+runtime.sessions[actor].cookie;
  const response=await fetch(runtime.api+'/api/v1/auth/session',{headers:{Cookie:cookie}});
  res.writeHead(response.status,{'Content-Type':'application/json','Cache-Control':'no-store','Set-Cookie':cookie+'; Path=/; HttpOnly; SameSite=Lax'}).end(Buffer.from(await response.arrayBuffer()));return;
 }
 if(url.pathname.startsWith('/api/')||url.pathname==='/__fixture/stats'||url.pathname==='/__fixture/edit-A-004'&&req.method==='POST'){
  const chunks=[];for await(const chunk of req)chunks.push(chunk);
  const headers={...req.headers};delete headers.host;delete headers.connection;delete headers['content-length'];
  const response=await fetch(runtime.api+url.pathname+url.search,{method:req.method,headers,body:['GET','HEAD'].includes(req.method)?undefined:Buffer.concat(chunks)});
  const outgoing=Object.fromEntries(response.headers);delete outgoing['content-encoding'];delete outgoing['content-length'];res.writeHead(response.status,outgoing).end(Buffer.from(await response.arrayBuffer()));return;
 }
 if(req.method!=='GET') {res.writeHead(405).end();return;}
 const file=path.resolve(dist,'.'+(url.pathname==='/'?'/e2e/message-pagination.html':decodeURIComponent(url.pathname))),rel=path.relative(dist,file);
 if(rel==='..'||rel.startsWith('..'+path.sep)||path.isAbsolute(rel)){res.writeHead(403).end();return;}
 res.writeHead(200,{'Content-Type':types[path.extname(file)]??'application/octet-stream','Cache-Control':'no-store'}).end(await readFile(file));
}catch{res.writeHead(500).end('Owned fixture request failed');}}).listen(5446,'127.0.0.1');
let closing=false;
async function close(){if(closing)return;closing=true;server.close();await writeFile(path.join(fixture,'stop'),'stop');for(let i=0;i<100&&!exited;i++)await new Promise(r=>setTimeout(r,100));if(!exited){child.kill();process.exitCode=1;}await writeFile(path.join(fixture,'go.log'),log);}
process.on('SIGINT',close);process.on('SIGTERM',close);
