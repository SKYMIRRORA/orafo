import {afterEach,describe,expect,it,vi} from 'vitest';
import {api} from './http';
import {readArchiveImportOperationById} from './project-archive-import';
afterEach(()=>vi.restoreAllMocks());
const id='a0000000-0000-4000-8000-000000000001',project='a0000000-0000-4000-8000-000000000002',branch='a0000000-0000-4000-8000-000000000003';
describe('storage-selected original import recovery',()=>{
 it('reads only the exact operation with no ZIP or local intent requirement',async()=>{const receipt={operationId:id,name:'原工程',state:'committed',reservedBytes:0,projectId:project,branchId:branch};const call=vi.spyOn(api,'request').mockResolvedValue(receipt);expect(await readArchiveImportOperationById(id)).toEqual(receipt);expect(call).toHaveBeenCalledExactlyOnceWith('GET','/projects/import-operations/'+id)});
 it('rejects invalid ids before transport and refuses another operation result',async()=>{const call=vi.spyOn(api,'request').mockResolvedValue({operationId:project,name:'原工程',state:'reserved',reservedBytes:1,projectId:null,branchId:null});await expect(readArchiveImportOperationById('wrong')).rejects.toThrow('原导入操作编号无效');expect(call).not.toHaveBeenCalled();await expect(readArchiveImportOperationById(id)).rejects.toThrow('原导入身份或回执无法核对')});
 it('never turns unknown or malformed outcomes into a completed project',async()=>{const call=vi.spyOn(api,'request').mockResolvedValue({operationId:id,name:'原工程',state:'awaiting_reconciliation',reservedBytes:128,projectId:null,branchId:null});expect((await readArchiveImportOperationById(id)).state).toBe('awaiting_reconciliation');call.mockResolvedValue({operationId:id,name:'原工程',state:'committed',reservedBytes:0,projectId:null,branchId:null});await expect(readArchiveImportOperationById(id)).rejects.toThrow();expect(call.mock.calls.every(args=>args[0]==='GET')).toBe(true)});
});
