import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
const root=fileURLToPath(new URL('..',import.meta.url)),dir=fileURLToPath(new URL('../.local/skill-manual-cross-tab/',import.meta.url));
process.env.ORAFO_HELP_EVIDENCE=`${dir}/browser-evidence/`;
export default defineConfig({
  testDir:'.',testMatch:['skill-manual-cross-tab.spec.ts','skill-manual.spec.ts','personal-command-cross-tab.spec.ts'],workers:1,retries:0,forbidOnly:true,timeout:60_000,expect:{timeout:12_000},outputDir:`${dir}/results`,
  reporter:[['line'],['json',{outputFile:`${dir}/results.json`}]],
  use:{baseURL:'http://127.0.0.1:5308',channel:'msedge',viewport:{width:1280,height:900},actionTimeout:12_000,screenshot:'only-on-failure',trace:'retain-on-failure'},
  webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5308',reuseExistingServer:false,timeout:30_000,env:{ORAFO_HELP_DIST:process.env.ORAFO_SKILL_CROSS_TAB_DIST??`${dir}/dist`,ORAFO_HELP_PORT:'5308',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}},
});
