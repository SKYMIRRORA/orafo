import fs from 'node:fs';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {fileURLToPath} from 'node:url';

const container=process.argv[2]||'orafo-sandbox-python-20261021';
const owner=process.argv[3]||'sandbox-python-20261021';
if(!['sandbox-python-20261021','sandbox-extended-20261021'].includes(owner))throw Error('unsupported launcher owner');
const run=args=>{const r=spawnSync('docker',args,{encoding:'utf8',maxBuffer:1<<20});if(r.status!==0)throw Error(r.stderr||'owned launcher command failed');return r.stdout;};
const [identity]=JSON.parse(run(['inspect',container]));
if(identity.Config.Labels?.['orafo.owner']!==owner||identity.Config.Labels?.['orafo.role']!=='trusted-launcher-not-guest'||identity.HostConfig.CgroupnsMode!=='private'||identity.HostConfig.PidMode==='host'||!identity.HostConfig.Privileged||identity.Mounts.some(x=>x.Destination==='/sys/fs/cgroup'||x.Destination.includes('docker.sock')))throw Error('unsafe or foreign launcher');
const script=path.join(path.dirname(fileURLToPath(import.meta.url)),'setup_python_cgroup.sh');
if(!fs.existsSync(script))throw Error('missing owned setup script');
run(['cp',script,`${container}:/setup-python-cgroup.sh`]);
run(['exec',container,'env',`ORAFO_OWNED_LAUNCHER=${owner}`,'bash','/setup-python-cgroup.sh']);
console.log(JSON.stringify({containerId:identity.Id,owner,privateCgroupDelegated:true}));
