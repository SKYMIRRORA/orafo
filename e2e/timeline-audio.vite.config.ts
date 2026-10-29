import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { fileURLToPath } from 'node:url';
const root=fileURLToPath(new URL('../',import.meta.url));
export default defineConfig({root:`${root}e2e/timeline-audio-fixture`,plugins:[react()],resolve:{alias:{'@':`${root}web`}},build:{outDir:process.env.ORAFO_TIMELINE_AUDIO_BUILD??`${root}.local/timeline-audio/component-dist`,emptyOutDir:false},server:{host:'127.0.0.1',port:5324,strictPort:true,fs:{allow:[root],deny:['**/.env*','**/.git/**','**/backend/**','**/.local/**']}}});
