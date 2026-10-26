import {fileURLToPath} from 'node:url';
import path from 'node:path';
import {defineConfig} from '@playwright/test';

const root=fileURLToPath(new URL('..',import.meta.url));
const evidence=path.resolve(root,'.local/r1026-02-execution/team-browser');
const dist=process.env.ORAFO_HELP_DIST?path.resolve(process.env.ORAFO_HELP_DIST):path.resolve(root,'.local/r1026-02-execution/web-dist');
// This task owns port 5311. The static server has no live API or dev login;
// browser fixtures intercept all APIs and reject any unlisted request.
process.env.ORAFO_HELP_EVIDENCE=evidence;
export default defineConfig({
 testDir:'.',testMatch:'agent-harness-team.spec.ts',workers:1,timeout:60_000,
 outputDir:path.join(evidence,'results'),
 reporter:[['line'],['json',{outputFile:path.join(evidence,'results.json')}]],
 use:{baseURL:'http://127.0.0.1:5311',channel:'msedge',viewport:{width:1440,height:900},actionTimeout:10_000,screenshot:'only-on-failure',trace:'retain-on-failure'},
 webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5311',reuseExistingServer:false,timeout:120_000,
  env:{ORAFO_HELP_DIST:dist,ORAFO_HELP_PORT:'5311',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}},
});
