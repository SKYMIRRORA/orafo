import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { defineConfig } from '@playwright/test';
const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = resolve(process.env.ORAFO_CREATION_AUDIT_EVIDENCE ?? `${root}/.local/c-group-qa/creation`);
process.env.ORAFO_HELP_EVIDENCE = evidence;
export default defineConfig({ testDir:'.', testMatch:'creation-page-audit.spec.ts', forbidOnly:true, retries:0, workers:1, timeout:45000, outputDir:`${evidence}/results`, reporter:[['line'],['json',{outputFile:`${evidence}/results.json`}]], use:{baseURL:'http://127.0.0.1:5489',channel:'msedge',viewport:{width:1440,height:900},actionTimeout:10000,screenshot:'only-on-failure',trace:'retain-on-failure'}, webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5489',reuseExistingServer:false,env:{ORAFO_HELP_DIST:resolve(process.env.ORAFO_CREATION_AUDIT_DIST ?? `${root}/.local/c-group-qa/dist`),ORAFO_HELP_PORT:'5489',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}} });
