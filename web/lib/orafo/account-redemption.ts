import { api, OrafoApiError, type Http } from './http';
import { browserOperationSlots, type BrowserOperationSlots } from './browser-operation-slots';
import { requireBrowserSlotLock } from './browser-slot-lock';
import { normalizeRedeemCode, type AccountControlsClient } from './account-controls';
export type RedemptionReceipt={credits:number;expiresAt:string;alreadyRedeemed:boolean};
type Pending={version:1;digest:string};
function pending(raw:string|null):Pending|null{if(raw===null)return null;const row=JSON.parse(raw);if(row.version!==1||typeof row.digest!=='string'||!/^[0-9a-f]{64}$/.test(row.digest))throw new Error('原兑换记录无法核对，原件仍保留。');return row;}
function receipt(value:unknown):RedemptionReceipt{const row=value as RedemptionReceipt;if(!row||!Number.isSafeInteger(row.credits)||row.credits<=0||typeof row.expiresAt!=='string'||!Number.isFinite(Date.parse(row.expiresAt))||typeof row.alreadyRedeemed!=='boolean')throw new Error('兑换回执尚未确认，请保留原兑换记录。');return row;}
export async function redeemCodeDigest(code:string){const normalized=normalizeRedeemCode(code);if(!normalized)throw new Error('兑换码须为4到32位字母、数字或连字符。');const hash=await crypto.subtle.digest('SHA-256',new TextEncoder().encode(normalized));return [...new Uint8Array(hash)].map(value=>value.toString(16).padStart(2,'0')).join('');}
export class AccountRedemptionClient {
 readonly key:string;
 constructor(private controls:AccountControlsClient,private owner:boolean,private viewCurrent:()=>void,private deps:{http?:Http;slots?:BrowserOperationSlots;locks?:LockManager}={}){this.key=controls.namespace+':redemption';}
 current=()=>{this.controls.current();this.viewCurrent();if(!this.owner)throw new Error('只有当前工作室所有者可以兑换。');};
 private slots(){return this.deps.slots??browserOperationSlots;}
 private http(){return this.deps.http??api;}
 async read(){this.current();const row=await this.slots().read(this.key,this.current);this.current();return pending(row.raw);}
 private async clear(original:Pending){const slot=await this.slots().read(this.key,this.current);this.current();if(slot.raw===null)return;if(JSON.stringify(pending(slot.raw))!==JSON.stringify(original)||!await this.slots().compareAndSet(this.key,slot,null,this.current))throw new Error('原兑换记录仍待核对。');this.current();}
 async recover(){const original=await this.read();this.current();if(!original)throw new Error('没有待核对的原兑换记录。');const value=receipt(await this.http().request('GET',`/billing/redemptions/${original.digest}`,undefined,undefined,{assertCurrent:this.current}));this.current();if(value.alreadyRedeemed!==true)throw new Error('原兑换入账尚未确认，原记录仍保留。');await this.clear(original);this.current();return value;}
 async submit(code:string,retry=false){this.current();const normalized=normalizeRedeemCode(code);if(!normalized)throw new Error('兑换码格式无效。');const digest=await redeemCodeDigest(normalized);this.current();const locks=this.deps.locks??requireBrowserSlotLock();return locks.request(this.key,{mode:'exclusive'},async()=>{this.current();const slot=await this.slots().read(this.key,this.current);this.current();let original=pending(slot.raw);
  if(original&&(!retry||original.digest!==digest))throw new Error('已有原兑换待核对；请查询原记录，不能换码重新提交。');
  if(retry&&!original)throw new Error('没有待核对的原兑换记录。');
  if(!original){original={version:1,digest};if(!await this.slots().compareAndSet(this.key,slot,JSON.stringify(original),this.current))throw new Error('其他窗口已保留原兑换，请查询原记录。');}
  this.current();let value:RedemptionReceipt;try{value=receipt(await this.http().request('POST','/billing/redemptions',{code:normalized},undefined,{assertCurrent:this.current}));this.current();}catch(error){this.current();if(!retry&&error instanceof OrafoApiError&&[400,401,403,404].includes(error.status)&&error.code!=='auth_scope_changed')await this.clear(original);throw error;}await this.clear(original);this.current();return value;
 });}
}
