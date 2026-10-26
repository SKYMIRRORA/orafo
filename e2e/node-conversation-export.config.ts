import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import {defineConfig} from '@playwright/test';
const root=fileURLToPath(new URL('..',import.meta.url)),dist=fileURLToPath(new URL('../.local/node-export-closure/dist/',import.meta.url));
const evidence=resolve(process.env.ORAFO_NODE_EXPORT_EVIDENCE??`${root}/.local/node-export-closure/app-final`);
process.env.ORAFO_HELP_EVIDENCE=evidence;
export default defineConfig({testDir:'.',testMatch:'node-conversation-export.spec.ts',outputDir:`${evidence}/results`,reporter:[['line'],['json',{outputFile:`${evidence}/results.json`}]],timeout:60000,workers:1,retries:0,use:{baseURL:'http://127.0.0.1:5311',channel:'msedge',viewport:{width:1280,height:840},actionTimeout:10000,screenshot:'only-on-failure',trace:'retain-on-failure'},webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5311',reuseExistingServer:false,env:{ORAFO_HELP_DIST:dist,ORAFO_HELP_PORT:'5311',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}}});
