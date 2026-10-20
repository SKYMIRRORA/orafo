"""Upgrade only the exact test daemon identified by its private metadata."""
import argparse
import json
import os
from pathlib import Path
import shutil
import signal
import subprocess
import time

p=argparse.ArgumentParser()
p.add_argument('--metadata-file',required=True)
p.add_argument('--new-profile',required=True)
p.add_argument('--start-script',required=True)
a=p.parse_args()
metadata=Path(a.metadata_file)
old=json.loads(metadata.read_text())
base=Path(old['base']).resolve()
pid=int(old['pid'])
exe=Path('/proc')/str(pid)/'exe'
if not exe.exists() or Path(os.readlink(exe)).resolve()!=Path(old['executable']).resolve():
    raise RuntimeError('recorded daemon identity changed; no process stopped')
for record in (base/'data/journal').glob('*.json'):
    if json.loads(record.read_text())['state'] not in ('succeeded','failed','cancelled'):
        raise RuntimeError('unsettled old operation; reconcile it before upgrade')
new=json.loads(Path(a.new_profile).read_text())
if Path(new['root']).resolve()!=base/'data':
    raise RuntimeError('upgrade must preserve the original journal root')
metadata.with_suffix('.previous.json').write_text(json.dumps(old,indent=2)+'\n')
os.kill(pid,signal.SIGTERM)
for _ in range(100):
    if not exe.exists():
        break
    time.sleep(.1)
else:
    raise RuntimeError('original daemon did not exit; no forced replacement')
next_binary=base/'sandboxd.next'
shutil.copyfile(Path(new['rootFS'])/'opt/orafo/sandboxd',next_binary)
next_binary.chmod(0o755)
os.replace(next_binary,base/'sandboxd')
shutil.copyfile(a.new_profile,base/'profile.json')
subprocess.check_call(['python3',a.start_script,'--base',str(base),
    '--token-file',old['tokenFile'],'--metadata-file',str(metadata)])
