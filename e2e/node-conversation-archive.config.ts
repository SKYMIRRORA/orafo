import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import {defineConfig} from '@playwright/test';
const root=fileURLToPath(new URL('..',import.meta.url)),dist=fileURLToPath(new URL('../.local/node-archive/dist/',import.meta.url));
const evidence=resolve(process.env.ORAFO_NODE_ARCHIVE_EVIDENCE??`${root}/.local/node-archive/app-final`);process.env.ORAFO_HELP_EVIDENCE=evidence;
export default defineConfig({testDir:'.',testMatch:['node-conversation-archive.spec.ts','node-conversation-export.spec.ts','history-search.spec.ts'],outputDir:`${evidence}/results`,reporter:[['line'],['json',{outputFile:`${evidence}/results.json`}]],timeout:60000,workers:1,retries:0,use:{baseURL:'http://127.0.0.1:5316',channel:'msedge',viewport:{width:1280,height:840},actionTimeout:10000,screenshot:'only-on-failure',trace:'retain-on-failure'},webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5316',reuseExistingServer:false,env:{ORAFO_HELP_DIST:dist,ORAFO_HELP_PORT:'5316',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}}});
