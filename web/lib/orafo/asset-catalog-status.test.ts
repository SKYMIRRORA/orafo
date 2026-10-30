import {afterEach,describe,expect,it,vi} from 'vitest';
import {api} from './http';
import {readTrashedAssetIds} from './asset-catalog';
afterEach(()=>vi.restoreAllMocks());
describe('catalogue recycle classification',()=>{
 it('classifies 10051 actual candidate identities in bounded batches without scanning 201 trash pages',async()=>{
  const ids=Array.from({length:10051},(_,i)=>'a0000000-0000-4000-8000-'+String(i+1).padStart(12,'0'));let largest=0,active=0,peak=0;
  const read=vi.spyOn(api,'request').mockImplementation((async(method:string,path:string)=>{expect(method).toBe('GET');const batch=new URL('https://local.test'+path).searchParams.get('ids')!.split(',');largest=Math.max(largest,batch.length);active++;peak=Math.max(peak,active);await Promise.resolve();active--;return {workspaceId:'workspace',states:batch.map(assetId=>({assetId,trashed:assetId===ids[10050]}))}}) as typeof api.request);
  expect([...await readTrashedAssetIds(ids)]).toEqual([ids[10050]]);expect(read).toHaveBeenCalledTimes(101);expect(largest).toBe(100);expect(peak).toBeLessThanOrEqual(4);
 });
 it('rejects incomplete classification rather than showing an unknown original as available',async()=>{vi.spyOn(api,'request').mockResolvedValue({workspaceId:'workspace',states:[]});await expect(readTrashedAssetIds(['a0000000-0000-4000-8000-000000000001'])).rejects.toThrow('回收站原件范围无法核对')});
});
