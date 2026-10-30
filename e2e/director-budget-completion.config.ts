import {defineConfig} from '@playwright/test';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
const root=fileURLToPath(new URL('..',import.meta.url)),evidence=resolve(process.env.ORAFO_DIRECTOR_BUDGET_EVIDENCE??`${root}/.local/director-budget-qa/browser`);
process.env.ORAFO_HELP_EVIDENCE=evidence;
export default defineConfig({testDir:'.',testMatch:'director-budget-completion.spec.ts',workers:1,retries:0,forbidOnly:true,timeout:60000,outputDir:`${evidence}/results`,reporter:[['line'],['json',{outputFile:`${evidence}/results.json`}]],use:{baseURL:'http://127.0.0.1:5519',channel:'msedge',viewport:{width:1440,height:900},actionTimeout:10000,screenshot:'only-on-failure',trace:'retain-on-failure'},webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5519',reuseExistingServer:false,env:{ORAFO_HELP_DIST:resolve(process.env.ORAFO_DIRECTOR_BUDGET_DIST??`${root}/.local/director-budget-qa/dist`),ORAFO_HELP_PORT:'5519',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}}});
