export default async function teardown(){
 const response=await fetch('http://127.0.0.1:5446/__fixture/stop',{method:'POST',signal:AbortSignal.timeout(15_000)});
 if(!response.ok)throw new Error('Owned message fixture did not stop cleanly');
}
