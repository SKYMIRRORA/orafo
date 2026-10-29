import {defineConfig} from '@playwright/test';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('..',import.meta.url)),evidence=path.resolve(process.env.ORAFO_MESSAGE_PAGINATION_EVIDENCE??path.join(root,'.local/message-pagination/browser'));
const browser=process.env.ORAFO_MESSAGE_PAGINATION_BROWSER??(process.env.CI?'chromium':'msedge');
export default defineConfig({testDir:'.',testMatch:'message-pagination.spec.ts',globalTeardown:'./message-pagination.teardown.mjs',workers:1,retries:0,forbidOnly:true,timeout:30_000,globalTimeout:180_000,expect:{timeout:6_000},outputDir:path.join(evidence,'results'),reporter:[['list'],['json',{outputFile:path.join(evidence,'results.json')}]],use:{baseURL:'http://127.0.0.1:5446',browserName:'chromium',channel:browser==='chromium'?undefined:browser,viewport:{width:1440,height:900},actionTimeout:5_000,screenshot:'only-on-failure',trace:'retain-on-failure'},webServer:{command:'node e2e/message-pagination.server.mjs',cwd:root,url:'http://127.0.0.1:5446/__ready',reuseExistingServer:false,timeout:45_000,env:{ORAFO_DEV_AUTO_LOGIN:'false'}}});
