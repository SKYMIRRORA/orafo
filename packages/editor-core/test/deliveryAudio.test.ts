import test from 'node:test';
import assert from 'node:assert/strict';
import {deliveryBindingForSelection,deliveryRequirementKind} from '../src/delivery.ts';
import {validBriefAudioTargets,type DeliverableRequirement} from '../src/brief.ts';
const req:DeliverableRequirement={id:'requirement',title:'固定音频',role:'audio',format:'wav',required:true,quantity:1,quality:'',assetIds:[]};
test('audio binding keeps a dedicated identity and same-source sidecars',()=>{
 assert.equal(deliveryRequirementKind(req),'audio');
 assert.deepEqual(deliveryBindingForSelection(req,'audio:fixed','中文'),{requirementId:req.id,kind:'audio',language:'中文',audioRenderId:'fixed'});
 for(const [role,format]of [['subtitles','srt'],['source-project','zip']]as const){
  assert.equal(deliveryBindingForSelection({...req,role,format},'audio:fixed')?.audioRenderId,'fixed');
  assert.equal(deliveryBindingForSelection({...req,role,format},'audio:fixed')?.renderId,undefined);
  assert.equal(deliveryBindingForSelection({...req,role,format},'video:fixed')?.renderId,'fixed');
 }
 assert.equal(deliveryRequirementKind({...req,role:undefined}),null);
 assert.equal(deliveryRequirementKind({...req,format:'mp3'}),null);
});
test('audio brief accepts nulls and never half-configured or nonfinite targets',()=>{
 assert.ok(validBriefAudioTargets({integratedLufs:null,toleranceLu:null,maxTruePeakDbtp:null}));
 assert.ok(validBriefAudioTargets({integratedLufs:-18,toleranceLu:1,maxTruePeakDbtp:-1}));
 assert.ok(validBriefAudioTargets({integratedLufs:null,toleranceLu:null,maxTruePeakDbtp:-1}));
 for(const t of [{integratedLufs:-18,toleranceLu:null,maxTruePeakDbtp:-1},{integratedLufs:-18,toleranceLu:11,maxTruePeakDbtp:-1},{integratedLufs:-18,toleranceLu:1,maxTruePeakDbtp:NaN}])assert.equal(validBriefAudioTargets(t),false);
});
