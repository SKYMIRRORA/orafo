import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import react from '@vitejs/plugin-react';
const root=fileURLToPath(new URL('..',import.meta.url)),port=Number(process.env.ORAFO_EXECUTION_DRAFTS_PORT??5295);
const server=await createServer({configFile:false,envFile:false,root,plugins:[react(),{name:'execution-draft-fixture',configureServer(server){server.middlewares.use(async(req,res,next)=>{if(req.url!=='/')return next();try{const html=await server.transformIndexHtml('/', '<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"></head><body><div id="root"></div><script type="module" src="/e2e/execution-form-drafts.fixture.tsx"></script></body></html>');res.setHeader('Content-Type','text/html');res.end(html);}catch(error){next(error);}});}}],resolve:{alias:{'@':path.join(root,'web')}},server:{host:'127.0.0.1',port,strictPort:true,fs:{allow:[root]}}});await server.listen();
