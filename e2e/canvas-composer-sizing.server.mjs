import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer } from 'vite';
import react from '@vitejs/plugin-react';
const root=fileURLToPath(new URL('..',import.meta.url));
const server=await createServer({configFile:false,envFile:false,root,plugins:[react(),{name:'composer-sizing-fixture',configureServer(server){server.middlewares.use(async(req,res,next)=>{if(req.url!=='/')return next();try{const html=await server.transformIndexHtml('/','<!doctype html><html lang="zh-CN"><head><meta charset="utf-8"></head><body><div id="root"></div><script type="module" src="/e2e/canvas-composer-sizing.fixture.tsx"></script></body></html>');res.setHeader('Content-Type','text/html');res.end(html);}catch(error){next(error);}});}}],resolve:{alias:{'@':path.join(root,'web')}},server:{host:'127.0.0.1',port:5295,strictPort:true,fs:{allow:[root]}}});await server.listen();
