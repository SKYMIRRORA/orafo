import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';

const directory = import.meta.dirname;
const file = name => path.join(directory, name);
const probe = name => JSON.parse(execFileSync('ffprobe', ['-v', 'error', '-show_streams', '-show_format', '-of', 'json', file(name)], {encoding:'utf8'}));
const run = args => execFileSync('ffmpeg', ['-hide_banner', '-loglevel', 'error', '-nostdin', '-n', ...args], {stdio:'pipe'});
const segments = [
  {id:'opening',text:'Keep the opening.',startTick:0,endTick:4000,color:'0x174B72'},
  {id:'deleted',text:'Delete this line.',startTick:4000,endTick:6000,color:'0xD48B36'},
  {id:'ending',text:'Keep the ending.',startTick:6000,endTick:12000,color:'0x286C52'},
];
for (const name of ['speech.wav','source.mov','source-preview.mp4','fixture.json']) assert(!fs.existsSync(file(name)), `Preserve existing ${name}`);
for (const segment of segments) {
  const source = probe(`${segment.id}.wav`);
  assert.equal(source.streams[0].sample_rate,'48000');
  assert.equal(source.streams[0].channels,1);
  segment.utteranceDuration = Number(source.format.duration);
  assert(segment.utteranceDuration < (segment.endTick-segment.startTick)/1000, 'Never truncate a spoken utterance to fit');
}
run(['-i',file('opening.wav'),'-i',file('deleted.wav'),'-i',file('ending.wav'),'-filter_complex',
  '[0:a]apad=whole_dur=4,atrim=duration=4,asetpts=PTS-STARTPTS[a0];[1:a]apad=whole_dur=2,atrim=duration=2,asetpts=PTS-STARTPTS[a1];[2:a]apad=whole_dur=6,atrim=duration=6,asetpts=PTS-STARTPTS[a2];[a0][a1][a2]concat=n=3:v=0:a=1[out]',
  '-map','[out]','-c:a','pcm_s16le','-ar','48000',file('speech.wav')]);
run(['-f','lavfi','-i',`color=c=${segments[0].color}:s=640x360:r=25:d=4`,
  '-f','lavfi','-i',`color=c=${segments[1].color}:s=640x360:r=25:d=2`,
  '-f','lavfi','-i',`color=c=${segments[2].color}:s=640x360:r=25:d=6`,
  '-i',file('speech.wav'),'-filter_complex','[0:v][1:v][2:v]concat=n=3:v=1:a=0[v]',
  '-map','[v]','-map','3:a','-c:v','libx264','-crf','18','-preset','fast','-pix_fmt','yuv420p','-c:a','pcm_s16le','-movflags','+faststart',file('source.mov')]);
run(['-i',file('source.mov'),'-map','0:v','-map','0:a','-c:v','copy','-c:a','aac','-b:a','192k','-movflags','+faststart',file('source-preview.mp4')]);
const result = probe('source.mov');
assert.equal(Number(result.format.duration),12);
assert.equal(result.streams.find(s=>s.codec_type==='video').nb_frames,'300');
assert.equal(result.streams.find(s=>s.codec_type==='audio').codec_name,'pcm_s16le');
const inventory = ['opening.wav','deleted.wav','ending.wav','speech.wav','source.mov','source-preview.mp4','create-speech.ps1','create-media.mjs'].map(name=>{
 const bytes=fs.readFileSync(file(name));return {path:name,bytes:bytes.length,sha256:createHash('sha256').update(bytes).digest('hex')};
});
const manifest = {schemaVersion:1,synthetic:true,voice:'Microsoft Zira Desktop',providerCalls:0,rights:'Original test sentences and generated solid-color cards; local operating-system speech. No recorded person or customer material.',timebase:1000,durationTick:12000,source:'source.mov',preview:'source-preview.mp4',segments,files:inventory,validation:{durationSeconds:12,frames:300,audioCodec:'pcm_s16le',allUtterancesFitWithoutTruncation:true},limits:['Fixture generation only; no product or timeline acceptance yet.','Transcript alignment is deliberately authored test data, not a provider accuracy or human listening claim.']};
fs.writeFileSync(file('fixture.json'),JSON.stringify(manifest,null,2)+'\n',{flag:'wx'});
console.log(JSON.stringify({passed:true,providerCalls:0,source:inventory.find(f=>f.path==='source.mov'),utteranceDurations:segments.map(s=>s.utteranceDuration),durationSeconds:12,frames:300}));
