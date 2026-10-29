import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const evidence=path.resolve(process.env.ORAFO_TEAM_RECIPE_RUNTIME_EVIDENCE??'.local/next-recipe/browser');

export default defineConfig({
  testDir:'.',testMatch:['team-recipe-runtime.spec.ts','specialty-runtime.spec.ts'],workers:1,retries:0,timeout:90_000,expect:{timeout:15_000},
  outputDir:path.join(evidence,'results'),
  reporter:[['line'],['json',{outputFile:path.join(evidence,'results.json')}]],
  use:{baseURL:'http://127.0.0.1:5447',channel:process.platform==='win32'?'msedge':'chromium',viewport:{width:1440,height:1000},screenshot:'only-on-failure'},
  webServer:{command:'node e2e/help-center.server.mjs',cwd:fileURLToPath(new URL('..',import.meta.url)),url:'http://127.0.0.1:5447',reuseExistingServer:false,env:{ORAFO_HELP_DIST:process.env.ORAFO_TEAM_RECIPE_RUNTIME_DIST??fileURLToPath(new URL('../.local/next-recipe/dist',import.meta.url)),ORAFO_HELP_PORT:'5447',ORAFO_DEV_AUTO_LOGIN:'false'}},
});
