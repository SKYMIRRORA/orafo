export type ArtboardText = {text?:string;width:number;height:number;fontSize?:number;fontWeight?:number;fontFamily?:string;letterSpacing?:number;lineHeight?:number};
/** Shared by the existing renderer and material-start fit gate; no alternate wrapping algorithm. */
export function artboardTextLayout(context:CanvasRenderingContext2D,element:ArtboardText){
  const size=element.fontSize??48;
  context.font=`${element.fontWeight??400} ${size}px "${(element.fontFamily??'Microsoft YaHei').replaceAll('"','')}", sans-serif`;
  context.textBaseline='top';context.letterSpacing=`${element.letterSpacing??0}px`;
  const segmenter=new Intl.Segmenter(undefined,{granularity:'grapheme'});
  const lines=(element.text??'').split('\n').flatMap(paragraph=>{const out:string[]=[];let line='';for(const {segment:character} of segmenter.segment(paragraph)){if(line&&context.measureText(line+character).width>element.width){out.push(line);line=character}else line+=character}out.push(line);return out});
  const advance=size*(element.lineHeight??1.3);
  const metrics=lines.map(line=>context.measureText(line));
  // Canvas 'top' baseline may still put real glyph ink above y=0 (YaHei: 4.375px).
  // Both the renderer and fit gate use this exact origin so accepted titles retain all ink.
  const originX=metrics.reduce((max,m)=>Math.max(max,Number.isFinite(m.actualBoundingBoxLeft)?m.actualBoundingBoxLeft:0),0);
  const originY=metrics.reduce((max,m,index)=>Math.max(max,Number.isFinite(m.actualBoundingBoxAscent)?m.actualBoundingBoxAscent-index*size*(element.lineHeight??1.3):0),0);
  const fits=originY+lines.length*advance<=element.height&&metrics.every((m,index)=>{
    const y=originY+index*size*(element.lineHeight??1.3);
    return Number.isFinite(m.width)&&originX+m.width<=element.width&&
      (!Number.isFinite(m.actualBoundingBoxLeft)||originX-m.actualBoundingBoxLeft>=0)&&
      (!Number.isFinite(m.actualBoundingBoxRight)||originX+m.actualBoundingBoxRight<=element.width)&&
      (!Number.isFinite(m.actualBoundingBoxAscent)||y-m.actualBoundingBoxAscent>=0)&&
      (!Number.isFinite(m.actualBoundingBoxDescent)||y+m.actualBoundingBoxDescent<=element.height);
  });
  return {lines,advance,originX,originY,fits};
}
export async function measureArtboardTextFit(elements:readonly ArtboardText[]):Promise<boolean>{
  if(!elements.length)return true;
  await document.fonts.ready;
  const context=document.createElement('canvas').getContext('2d');if(!context)throw new Error('无法核对标题排版');
  return elements.every(element=>artboardTextLayout(context,element).fits);
}
