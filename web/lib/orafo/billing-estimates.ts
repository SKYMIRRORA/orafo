import {quoteGeneration, type GenerationQuote, type GenerationQuoteLine} from './generation-quote';
export type BillingEstimates={version:string;image:GenerationQuoteLine;video480:GenerationQuoteLine;video720:GenerationQuoteLine;video1080:GenerationQuoteLine};
export function billingEstimates(quote:GenerationQuote):BillingEstimates {
 if(!quote.version||quote.estimate||quote.lines.reduce((sum,line)=>sum+line.credits,0)!==quote.credits||quote.lines.length!==4||quote.lines.some(line=>!line.model||line.calls!==1||!Number.isSafeInteger(line.perCall)||line.perCall<=0||line.credits!==line.perCall))throw new Error('价目不完整，暂不估算生成数量。');
 const [image,video480,video720,video1080]=quote.lines;
 return {version:quote.version,image,video480,video720,video1080};
}
/** This existing endpoint computes prices only: no provider call or reservation. */
export async function readBillingEstimates(){return billingEstimates(await quoteGeneration([{modality:'image',calls:1},{modality:'video',calls:1,durationSeconds:5,resolution:'480P',firstFrame:false},{modality:'video',calls:1,durationSeconds:5,resolution:'720P',firstFrame:false},{modality:'video',calls:1,durationSeconds:5,resolution:'1080P',firstFrame:false}]))}
