"""Start this task's trusted WSL test daemon; never print the service token."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import time
import urllib.request

p=argparse.ArgumentParser()
p.add_argument('--base',required=True)
p.add_argument('--token-file',required=True)
p.add_argument('--metadata-file',required=True)
a=p.parse_args()
base=Path(a.base).resolve()
profile=json.loads((base/'profile.json').read_text())
token=Path(a.token_file).read_text()
if len(token)<32 or '\n' in token:
    raise RuntimeError('invalid private token file')
log=open(base/'sandboxd.log','ab',buffering=0)
proc=subprocess.Popen([str(base/'sandboxd'),'--profile',str(base/'profile.json'),
    '--listen','127.0.0.1:8810','--test-loopback','--token-file',a.token_file],
    stdin=subprocess.DEVNULL,stdout=log,stderr=log,start_new_session=True,
    env={'PATH':'/usr/bin:/bin','LANG':'C','ORAFO_SANDBOX_TEST_PROFILE':'true'})
for _ in range(150):
    if proc.poll() is not None:
        raise RuntimeError('sandboxd failed; inspect private daemon log')
    try:
        req=urllib.request.Request('http://127.0.0.1:8810/v1/capabilities',headers={'Authorization':'Bearer '+token})
        with urllib.request.urlopen(req,timeout=1) as response:
            cap=json.load(response)
        if cap['profileDigest']!=profile['profileDigest']:
            raise RuntimeError('another service owns selected port')
        break
    except OSError:
        time.sleep(.2)
else:
    raise RuntimeError('daemon did not become ready')
result={'url':'http://127.0.0.1:8810','profileDigest':profile['profileDigest'],
    'pid':proc.pid,'executable':str(base/'sandboxd'),'base':str(base),
    'wslDistribution':'Ubuntu-22.04','runtime':'runsc release-20261012.0',
    'testProfile':True,'tokenFile':a.token_file}
Path(a.metadata_file).write_text(json.dumps(result,indent=2)+'\n')
print(json.dumps({k:v for k,v in result.items() if k!='tokenFile'}))
