import { defineConfig } from '@playwright/test';
import { resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url)),evidence=resolve(process.env.ORAFO_TIMELINE_AUDIO_EVIDENCE??`${root}.local/timeline-audio/app`);
export default defineConfig({testDir:'.',testMatch:'timeline-audio.spec.ts',forbidOnly:true,workers:1,retries:0,timeout:45000,outputDir:`${evidence}/results`,reporter:[['line'],['json',{outputFile:`${evidence}/results.json`}]],use:{baseURL:'http://127.0.0.1:5324',channel:'msedge',viewport:{width:1280,height:900},trace:'retain-on-failure',screenshot:'only-on-failure'},webServer:{command:'node e2e/help-center.server.mjs',cwd:root,url:'http://127.0.0.1:5324',reuseExistingServer:false,env:{ORAFO_HELP_DIST:resolve(process.env.ORAFO_TIMELINE_AUDIO_DIST??`${root}.local/timeline-audio/component-dist`),ORAFO_HELP_PORT:'5324',ORAFO_DEV_AUTO_LOGIN:'false',ORAFO_API_TARGET:'http://127.0.0.1:1'}}});
