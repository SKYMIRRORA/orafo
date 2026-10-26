import {defineConfig} from '@playwright/test';
import {existsSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const root=fileURLToPath(new URL('..',import.meta.url));
const dist=process.env.ORAFO_HEADER_DIST,phase=process.env.ORAFO_HEADER_PHASE??'final';
if(!dist||!path.isAbsolute(dist)||!existsSync(path.join(dist,'index.html')))throw Error('ORAFO_HEADER_DIST must name an existing absolute frozen App build.');
if(!/^[a-z0-9-]{1,48}$/.test(phase))throw Error('Invalid header evidence phase.');
const evidence=path.join(root,'.local','canvas-header',phase);
process.env.ORAFO_HELP_EVIDENCE=evidence;
export default defineConfig({testDir:'.',testMatch:'canvas-header.spec.ts',workers:1,retries:0,forbidOnly:true,timeout:60000,outputDir:path.join(evidence,'results'),reporter:[['list'],['json',{outputFile:path.join(evidence,'results.json')}]],use:{baseURL:'http://127.0.0.1:5318',channel:'msedge',screenshot:'only-on-failure',trace:'retain-on-failure'},webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5318',reuseExistingServer:false,env:{ORAFO_HELP_PORT:'5318',ORAFO_HELP_DIST:dist,ORAFO_API_TARGET:'http://127.0.0.1:1',ORAFO_DEV_AUTO_LOGIN:'false'}}});
