import childProcess from 'node:child_process';
import { syncBuiltinESMExports } from 'node:module';
import { promisify } from 'node:util';

// Fault injection runs only in an owned fresh test process. It delays one
// native ACL subprocess immediately before or after its real pathname check.
// Every owner, DACL and link check still runs through the real PowerShell code.
export function delayNextNativeLockCheck({ afterCheck = false } = {}) {
  const native = childProcess.execFile, nativeAsync = promisify(native);
  let paused = false;
  function delayed(...args) { return native(...args); }
  delayed[promisify.custom] = async (...args) => {
    const env = args[2]?.env;
    if (!paused && env?.ORAFO_INTENT_PRIVATE_MODE === 'check' && env.ORAFO_INTENT_PRIVATE_PATH?.endsWith('.lock')) {
      paused = true;
      const checked = afterCheck ? await nativeAsync(...args) : undefined;
      const release = new Promise(resolve => process.stdin.once('data', resolve));
      console.log(`${afterCheck ? 'NATIVE_LOCK_CHECK_PASSED_AND_PAUSED' : 'NATIVE_LOCK_CHECK_PAUSED'}\nREADY`);
      await release;
      if (afterCheck) return checked;
    }
    return nativeAsync(...args);
  };
  childProcess.execFile = delayed;
  syncBuiltinESMExports();
}
