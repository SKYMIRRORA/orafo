import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
const root=fileURLToPath(new URL('..',import.meta.url)),port=Number(process.env.ORAFO_EXECUTION_DRAFTS_PORT??5295);
export default defineConfig({testDir:'.',testMatch:'execution-form-drafts.spec.ts',workers:1,retries:0,timeout:45000,outputDir:path.join(root,'.local/execution-form-drafts/results'),reporter:[['list']],use:{baseURL:`http://127.0.0.1:${port}`,channel:'msedge',viewport:{width:1280,height:840}},webServer:{command:`node e2e/execution-form-drafts.server.mjs`,cwd:root,url:`http://127.0.0.1:${port}`,reuseExistingServer:false,env:{ORAFO_EXECUTION_DRAFTS_PORT:String(port),ORAFO_API_TARGET:'http://127.0.0.1:1',ORAFO_DEV_AUTO_LOGIN:'false'}}});
