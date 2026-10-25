import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
const root=fileURLToPath(new URL('..',import.meta.url)), dist=fileURLToPath(new URL('../.local/community-realm/dist',import.meta.url));
const output=fileURLToPath(new URL('../.local/community-realm/browser',import.meta.url));
process.env.ORAFO_HELP_EVIDENCE=`${output}/http`;
export default defineConfig({
 testDir:'.',testMatch:['community-account.spec.ts','community-realm.spec.ts'],workers:1,retries:0,forbidOnly:true,timeout:45_000,outputDir:`${output}/results`,reporter:[['list'],['json',{outputFile:`${output}/results.json`}]],
 use:{baseURL:'http://127.0.0.1:5199',actionTimeout:10_000,viewport:{width:1280,height:840},launchOptions:{executablePath:process.env.ORAFO_TEST_BROWSER??'C:/Program Files/Google/Chrome/Application/chrome.exe'},screenshot:'only-on-failure',trace:'retain-on-failure'},
 webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5199',reuseExistingServer:false,timeout:30_000,env:{ORAFO_HELP_DIST:dist,ORAFO_HELP_PORT:'5199',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}},
});
