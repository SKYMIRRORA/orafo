import {RenderError} from '../request.mjs';

// These pinned fonts are single regular faces. Declaring a variable range
// suppresses the browser's synthetic bold used by the accepted editor.
export const graphicFontFaceWeight='400';
export function validateStaticRegularFont(bytes){
 if(!Buffer.isBuffer(bytes)||bytes.length<12)throw new RenderError('ARTBOARD_FONT_POLICY_CHANGED');
 const signature=bytes.readUInt32BE(0),count=bytes.readUInt16BE(4);
 if((signature!==0x00010000&&signature!==0x4f54544f)||count<1||count>256||12+16*count>bytes.length)throw new RenderError('ARTBOARD_FONT_POLICY_CHANGED');
 const seen=new Set();let weight;
 for(let i=0;i<count;i++){
  const at=12+16*i,tag=bytes.toString('ascii',at,at+4),offset=bytes.readUInt32BE(at+8),length=bytes.readUInt32BE(at+12);
  if(seen.has(tag)||offset>bytes.length||length>bytes.length-offset||tag==='fvar')throw new RenderError('ARTBOARD_FONT_POLICY_CHANGED');
  seen.add(tag);
  if(tag==='OS/2'){if(length<8)throw new RenderError('ARTBOARD_FONT_POLICY_CHANGED');weight=bytes.readUInt16BE(offset+4);}
 }
 if(weight!==400)throw new RenderError('ARTBOARD_FONT_POLICY_CHANGED');
 return {fontFaceWeight:graphicFontFaceWeight,os2WeightClass:weight,variable:false};
}
