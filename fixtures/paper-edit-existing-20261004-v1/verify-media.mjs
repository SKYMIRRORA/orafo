import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {createHash} from 'node:crypto';
const file = name => path.join(import.meta.dirname,name);
const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const decode = name => execFileSync('ffmpeg',['-hide_banner','-loglevel','error','-nostdin','-i',file(name),'-map','0:a:0','-f','s16le','-acodec','pcm_s16le','-ar','48000','-ac','1','pipe:1'],{maxBuffer:5*1024*1024});
const expected=Buffer.alloc(48000*2*12);
for(const [name,offset,end] of [['opening',0,4],['deleted',4,6],['ending',6,12]]) {
 const samples=decode(name+'.wav');
 assert(samples.some(value=>value!==0));
 assert(samples.length<=(end-offset)*48000*2);
 samples.copy(expected,offset*48000*2);
}
const sourceAudio=decode('source.mov');
assert.deepEqual(sourceAudio,expected,'Every source audio sample must equal the original utterance or explicit zero padding');
assert.deepEqual(decode('speech.wav'),expected);
const pixels=execFileSync('ffmpeg',['-hide_banner','-loglevel','error','-nostdin','-i',file('source.mov'),'-vf',"select='eq(n,99)+eq(n,100)+eq(n,149)+eq(n,150)',crop=2:2:320:180,scale=1:1",'-fps_mode','passthrough','-f','rawvideo','-pix_fmt','rgb24','pipe:1'],{maxBuffer:1024});
assert.equal(pixels.length,12);
const expectedColors=[[23,75,114],[212,139,54],[212,139,54],[40,108,82]];
for(let frame=0;frame<4;frame++)for(let channel=0;channel<3;channel++)assert(Math.abs(pixels[frame*3+channel]-expectedColors[frame][channel])<=4);
const result={passed:true,providerCalls:0,productAcceptance:false,sourceSHA256:hash(fs.readFileSync(file('source.mov'))),fixtureSHA256:hash(fs.readFileSync(file('fixture.json'))),decodedAudioSHA256:hash(sourceAudio),decodedAudioSamples:sourceAudio.length/2,allAudioSamplesMatchOriginalUtterancesAndPadding:true,frameBoundaries:[{frame:99,time:3.96,color:'opening'},{frame:100,time:4,color:'deleted'},{frame:149,time:5.96,color:'deleted'},{frame:150,time:6,color:'ending'}],actualRGB:[...pixels],transcriptIsAuthoredTestData:true};
fs.writeFileSync(file('verification.json'),JSON.stringify(result,null,2)+'\n',{flag:'wx'});
console.log(JSON.stringify(result));
