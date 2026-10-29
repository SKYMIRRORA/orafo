import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
const root=fileURLToPath(new URL('..',import.meta.url)),port=Number(process.env.ORAFO_CANVAS_STRESS_PORT??5295),dist=process.env.ORAFO_CANVAS_STRESS_DIST;
if(!Number.isInteger(port)||port<1||port>65535||!dist)throw Error('Set an isolated port and an existing production ORAFO_CANVAS_STRESS_DIST.');
const evidence=path.resolve(process.env.ORAFO_CANVAS_STRESS_EVIDENCE??'.local/canvas-structure-stress');
process.env.ORAFO_HELP_EVIDENCE=path.join(evidence,'helper');
export default defineConfig({testDir:'.',testMatch:'canvas-structure-stress.spec.ts',workers:1,retries:0,timeout:120000,outputDir:path.join(evidence,'results'),reporter:[['list'],['json',{outputFile:path.join(evidence,'results.json')}]],use:{baseURL:`http://127.0.0.1:${port}`,channel:'msedge',viewport:{width:1280,height:840}},webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:`http://127.0.0.1:${port}`,reuseExistingServer:false,env:{ORAFO_HELP_PORT:String(port),ORAFO_HELP_DIST:path.resolve(dist),ORAFO_API_TARGET:'http://127.0.0.1:1',ORAFO_DEV_AUTO_LOGIN:'false'}}});
