import {fileURLToPath} from 'node:url';import path from 'node:path';import {readProfile,render} from './render.mjs';
const dir=path.dirname(fileURLToPath(import.meta.url));
const abort=new AbortController();for(const signal of ['SIGTERM','SIGINT'])process.on(signal,()=>abort.abort());
try{
  if(process.argv.length===3&&process.argv[2]==='--profile'){
    const p=readProfile(dir);process.stdout.write(JSON.stringify({schemaVersion:1,rendererVersion:p.rendererVersion,digest:p.digest,nodeVersion:p.nodeVersion,browserVersion:p.browserVersion,fonts:p.fonts.map(f=>({id:f.id,sha256:f.sha256})),moduleSHA256:p.moduleSHA256,baseProfileDigest:p.baseProfileDigest})+'\n');
  }else if(process.argv.length===2){
    const chunks=[];let size=0;for await(const c of process.stdin){size+=c.length;if(size>150*1024*1024)throw new Error('ARTBOARD_INPUT_TOO_LARGE');chunks.push(c);}
    const raw=Buffer.concat(chunks),input=JSON.parse(raw.toString('utf8'));process.stdout.write(JSON.stringify(await render(dir,input,raw,abort.signal))+'\n');
  }else throw new Error('ARTBOARD_ARGUMENT_INVALID');
}catch(e){const code=e?.code?.startsWith('ARTBOARD_')?e.code:String(e?.message??'').match(/ARTBOARD_[A-Z_]+/)?.[0]??'ARTBOARD_RENDER_FAILED';process.stderr.write(JSON.stringify({code})+'\n');process.exitCode=1;}
