import { test } from 'node:test';
import assert from 'node:assert/strict';
import { exportTranscript, textPatches, transcriptTime, type TranscriptDocument } from '../src/transcript.ts';

test('source subtitle export orders corrected source intervals without changing sentence identities',()=>{
 const segments=[{startTick:62005,endTick:63100,text:'第二句'},{startTick:59000,endTick:60100,text:'第一句'}];
 assert.equal(exportTranscript(segments,'srt'),'1\n00:00:59,000 --> 00:01:00,100\n第一句\n\n2\n00:01:02,005 --> 00:01:03,100\n第二句\n');
 assert.equal(segments[0].text,'第二句');
 assert.match(exportTranscript(segments,'vtt'),/^WEBVTT\n\n00:00:59\.000 --> 00:01:00\.100/);
 assert.equal(transcriptTime(3600123),'01:00:00.123');
});
test('text and speaker correction never sneaks timing changes into ordinary save',()=>{
 const base:TranscriptDocument={schemaVersion:1,language:'zh',granularity:'sentence',speakers:[],segments:[{id:'segment',startTick:100,endTick:300,text:'原文',speakerId:'s1',confidence:null,alignment:'provider'}]};
 const draft=structuredClone(base);draft.segments[0]={...draft.segments[0],text:'校正',speakerId:'s2',startTick:50};
 assert.deepEqual(textPatches(base,draft),[{id:'segment',text:'校正',speakerId:'s2'}]);
 draft.segments[0]={...base.segments[0],startTick:50};assert.deepEqual(textPatches(base,draft),[]);
});
