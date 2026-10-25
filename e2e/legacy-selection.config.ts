import { defineConfig } from '@playwright/test';
import base from './canvas-structure-stress.config';
if(!process.env.ORAFO_CANVAS_STRESS_PORT)throw Error('Set the assigned isolated static port; this suite must not claim a shared frontend.');
export default defineConfig({...base,timeout:30000,testMatch:['legacy-selection.spec.ts','history-search.spec.ts']});
