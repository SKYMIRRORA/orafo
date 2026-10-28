import {afterEach,describe,expect,it,vi} from 'vitest';
import {startOriginalReadRecovery} from './use-original-read-recovery';
afterEach(()=>vi.useRealTimers());
describe('original-ID read recovery is bounded and retires',()=>{
 it('reads at most three times even if every read remains unknown',async()=>{vi.useFakeTimers();const read=vi.fn(async()=>{throw Error('still unknown')});startOriginalReadRecovery(read);await vi.advanceTimersByTimeAsync(60_000);expect(read).toHaveBeenCalledTimes(3)});
 it('retirement prevents a later GET after close or identity change',async()=>{vi.useFakeTimers();const read=vi.fn(async()=>undefined);const stop=startOriginalReadRecovery(read);await vi.advanceTimersByTimeAsync(1000);expect(read).toHaveBeenCalledTimes(1);stop();await vi.advanceTimersByTimeAsync(60_000);expect(read).toHaveBeenCalledTimes(1)});
});
