import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
export default defineConfig({testDir:'.',testMatch:'assistant-scroll.spec.ts',workers:1,retries:0,timeout:60000,outputDir:'../.local/assistant-scroll/results',reporter:[['list']],use:{baseURL:'http://127.0.0.1:5295',channel:'msedge',viewport:{width:1280,height:840}},webServer:{command:'node e2e/assistant-scroll.server.mjs',cwd:fileURLToPath(new URL('..',import.meta.url)),url:'http://127.0.0.1:5295',reuseExistingServer:false,env:{ORAFO_API_TARGET:'http://127.0.0.1:1',ORAFO_DEV_AUTO_LOGIN:'false'}}});
