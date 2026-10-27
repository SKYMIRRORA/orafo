import childProcess from 'node:child_process';
import { syncBuiltinESMExports } from 'node:module';
import { promisify } from 'node:util';

// Fault injection runs only in an owned fresh test process. It delays one
// native ACL subprocess at its real pathname boundary; the real PowerShell
// implementation still performs every owner, DACL and link check afterward.
export function delayNextNativeLockCheck() {
  const native = childProcess.execFile, nativeAsync = promisify(native);
  let paused = false;
  function delayed(...args) { return native(...args); }
  delayed[promisify.custom] = async (...args) => {
    const env = args[2]?.env;
    if (!paused && env?.ORAFO_INTENT_PRIVATE_MODE === 'check' && env.ORAFO_INTENT_PRIVATE_PATH?.endsWith('.lock')) {
      paused = true;
      const release = new Promise(resolve => process.stdin.once('data', resolve));
      console.log('NATIVE_LOCK_CHECK_PAUSED\nREADY');
      await release;
    }
    return nativeAsync(...args);
  };
  childProcess.execFile = delayed;
  syncBuiltinESMExports();
}
