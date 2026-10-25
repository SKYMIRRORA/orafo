import { defineConfig } from '@playwright/test';
import base from './canvas-structure-stress.config';
export default defineConfig({...base,testMatch:['node-relations.spec.ts','canvas-structure-regression.spec.ts']});
