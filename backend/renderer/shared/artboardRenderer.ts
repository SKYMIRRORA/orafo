import {artboardTextLayout} from './artboardTextLayout';

// Extracted from editors.tsx::renderArtboard. Both browser editor and controlled
// rendering consume this module; resource loading is supplied by their host.
export type ArtboardLayer = {
  id:string;type:'image'|'text'|'rect';x:number;y:number;width:number;height:number;
  opacity:number;rotation:number;hidden?:boolean;assetId?:string;url?:string;
  text?:string;fontSize?:number;fontFamily?:string;fontWeight?:number;
  letterSpacing?:number;lineHeight?:number;color?:string;
};
export type Artboard = {width:number;height:number;background:string;elements:ArtboardLayer[]};
export type ArtboardOptions = {loadImage:(layer:ArtboardLayer)=>Promise<CanvasImageSource|null>;requireTextFit?:boolean};

export async function renderArtboard(board:Artboard,options:ArtboardOptions):Promise<HTMLCanvasElement>{
  await document.fonts.ready;
  // Keep the established editor's integer canvas rounding; the controlled
  // server protocol separately requires integer input before this function.
  const width=Math.round(board.width),height=Math.round(board.height);
  if(!Number.isSafeInteger(width)||!Number.isSafeInteger(height)||width<=0||height<=0||width*height>33_554_432)throw new Error('ARTBOARD_SIZE_INVALID');
  const output=document.createElement('canvas');output.width=width;output.height=height;
  const c=output.getContext('2d',{colorSpace:'srgb'});if(!c)throw new Error('ARTBOARD_CANVAS_UNAVAILABLE');
  c.fillStyle=board.background;c.fillRect(0,0,board.width,board.height);
  for(const element of board.elements){
    if(element.hidden)continue;
    c.save();c.globalAlpha=element.opacity;c.translate(element.x+element.width/2,element.y+element.height/2);c.rotate(element.rotation*Math.PI/180);c.translate(-element.width/2,-element.height/2);
    if(element.type==='rect'){c.fillStyle=element.color??'#e0dfd5';c.fillRect(0,0,element.width,element.height);}
    if(element.type==='text'){
      c.beginPath();c.rect(0,0,element.width,element.height);c.clip();
      const layout=artboardTextLayout(c,element);if(options.requireTextFit&&!layout.fits)throw new Error('ARTBOARD_TEXT_OVERFLOW');
      c.fillStyle=element.color??'#19372f';layout.lines.forEach((line,index)=>c.fillText(line,layout.originX,layout.originY+index*(element.fontSize??48)*(element.lineHeight??1.3)));
    }
    if(element.type==='image'){const source=await options.loadImage(element);if(source)c.drawImage(source,0,0,element.width,element.height);}
    c.restore();
  }
  return output;
}
