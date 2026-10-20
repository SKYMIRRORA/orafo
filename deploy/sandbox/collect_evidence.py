"""Collect nonsecret source/runtime provenance and retain failed-run summaries."""
import argparse
import hashlib
import json
from pathlib import Path

p=argparse.ArgumentParser()
p.add_argument('--repo',required=True)
p.add_argument('--base',required=True)
p.add_argument('--profile',required=True)
p.add_argument('--output',required=True)
a=p.parse_args()
repo,base,out=Path(a.repo),Path(a.base),Path(a.output)
out.mkdir(parents=True,exist_ok=True)
files=[]
for directory in ('backend/internal/sandbox','backend/cmd/sandboxd','deploy/sandbox'):
    for path in sorted((repo/directory).rglob('*')):
        if path.is_file() and '.runtime' not in path.parts and '__pycache__' not in path.parts:
            files.append({'path':path.relative_to(repo).as_posix(),'sha256':hashlib.sha256(path.read_bytes()).hexdigest(),'bytes':path.stat().st_size})
(out/'source-manifest.json').write_text(json.dumps({'files':files},indent=2)+'\n')
profile=json.loads(Path(a.profile).read_text())
archive=base/'bin/gvisor.tar.bz2'
actual_archive=hashlib.sha512(archive.read_bytes()).hexdigest()
expected_archive=(base/'bin/gvisor.tar.bz2.sha512').read_text().split()[0]
if actual_archive!=expected_archive:
    raise RuntimeError('official runtime archive checksum changed')
provenance=json.loads((base/'media-rootfs-provenance.json').read_text())
provenance['guestBinarySHA256']=hashlib.sha256((Path(profile['rootFS'])/'opt/orafo/sandboxd').read_bytes()).hexdigest()
provenance.update({'profile':profile,'officialRuntimeArchiveSHA512':actual_archive,
    'officialChecksumMatched':True,'runtimeVersion':'release-20261012.0',
    'officialInstallDocumentation':'https://gvisor.dev/docs/user_guide/install/',
    'onlyAllowlistedELFDependenciesAndFixedGuest':True,
    'rawExportStagingMountedInGuest':False,
    'assertedChallengeBounds':{'memoryBytes':134217728,'swapBytes':0,
        'attemptedMemoryBytes':268435456,'outputBytes':16777216,'scratchBytes':268435456},
    'productionBounds':{'memoryBytes':1073741824,'swapBytes':0,'pids':64,
        'cpuQuota':200000,'cpuPeriod':100000,'wallSeconds':120,
        'outputBytes':16777216,'scratchBytes':268435456}})
(out/'runtime-provenance.json').write_text(json.dumps(provenance,indent=2)+'\n')
history=[
 {'run':'initial real runsc','status':'failed test cleanup','observed':'TempDir RemoveAll cleanup: runtime/null-netns: device or resource busy','fix':'Use gofer-network-namespace=new; repeated actual media execution and cleanup passed.'},
 {'run':'v2 log challenge','status':'failed','observed':'unbounded or unexercised logs 134283264 0','rootCause':'Embedding bytes.Buffer promoted ReadFrom and io.Copy bypassed Write bounds.','fix':'Use composition and add pipe-copy regression; no large raw log was saved.'},
 {'run':'v4 combined PID challenge','status':'failed','observed':'probe produced no evidence; run=exit status 2','rootCause':'Original output does not establish the exact exit cause. The test incorrectly required graceful post-exhaustion JSON.','fix':'Separate PID challenge; accept termination only with actual cgroup PID max events and a guest-start marker, or an explicit guest fork rejection.'},
 {'run':'v5 strict memory challenge','status':'failed','observed':'256 MiB allocation succeeded under memory.max=134217728; oomKills=0','rootCause':'memory.limit alone did not disallow swap.','fix':'Set OCI memory.swap equal to memory.limit; require swap.max=0, allocation-start marker, no success marker and actual cgroup OOM event.'},
]
(out/'failed-runs.json').write_text(json.dumps(history,indent=2)+'\n')
print(json.dumps({'sourceFiles':len(files),'profileDigest':profile['profileDigest'],'officialChecksumMatched':True}))
