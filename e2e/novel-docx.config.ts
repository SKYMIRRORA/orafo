import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
const root=fileURLToPath(new URL('..',import.meta.url));
const evidence=fileURLToPath(new URL('../.local/novel-docx/browser/',import.meta.url));
const dist=fileURLToPath(new URL('../.local/novel-docx/dist/',import.meta.url));
process.env.ORAFO_HELP_EVIDENCE=evidence;
export default defineConfig({testDir:'.',testMatch:'novel-docx.spec.ts',outputDir:`${evidence}/results`,reporter:[['line'],['json',{outputFile:`${evidence}/results.json`}]],timeout:60000,workers:1,retries:0,use:{baseURL:'http://127.0.0.1:5310',channel:'msedge',viewport:{width:1280,height:900},actionTimeout:10000,screenshot:'only-on-failure',trace:'retain-on-failure'},webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5310',reuseExistingServer:false,timeout:120000,env:{ORAFO_HELP_DIST:dist,ORAFO_HELP_PORT:'5310',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}}});
