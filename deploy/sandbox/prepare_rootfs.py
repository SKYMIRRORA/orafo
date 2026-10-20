"""Create a new allowlisted guest root from a trusted exported dependency image.

Run as root on Linux. Never use this utility with an untrusted image: ldd runs
inside the trusted staging root. No source environment, project, home, image
metadata, credentials, package manager or shell is copied to the guest root.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess

def resolve_in_root(root, virtual):
    parts = list(Path(virtual).parts[1:])
    resolved = []
    follows = 0
    while parts:
        part = parts.pop(0)
        if part in ('', '.'):
            continue
        if part == '..':
            if not resolved:
                raise RuntimeError('dependency escaped staging root')
            resolved.pop()
            continue
        path = root.joinpath(*resolved, part)
        if path.is_symlink():
            follows += 1
            if follows > 40:
                raise RuntimeError('cyclic dependency link')
            target = os.readlink(path)
            if target.startswith('/'):
                resolved = []
            parts = list(Path(target).parts[1:] if target.startswith('/') else Path(target).parts) + parts
        else:
            resolved.append(part)
    return root.joinpath(*resolved)

def main():
    p = argparse.ArgumentParser()
    p.add_argument('--source', required=True)
    p.add_argument('--output', required=True)
    p.add_argument('--guest-binary', required=True)
    p.add_argument('--source-image-digest', required=True)
    a = p.parse_args()
    source, output = Path(a.source).resolve(), Path(a.output).resolve()
    output.mkdir(mode=0o755, parents=False, exist_ok=False)
    paths = {'/usr/bin/ffmpeg', '/usr/bin/ffprobe'}
    for binary in sorted(paths):
        result = subprocess.check_output(['chroot', str(source), '/usr/bin/ldd', binary], text=True)
        if 'not found' in result:
            raise RuntimeError('unresolved media dependency')
        paths.update(re.findall(r'(/[^\s()]+)', result))
    manifest = []
    for virtual in sorted(paths):
        original = resolve_in_root(source, virtual)
        if not original.is_file():
            raise RuntimeError('nonregular media dependency')
        dest = output / virtual.lstrip('/')
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(original, dest)
        dest.chmod(0o755)
        manifest.append({'path': virtual, 'sha256': hashlib.sha256(dest.read_bytes()).hexdigest()})
    guest = output / 'opt/orafo/sandboxd'
    guest.parent.mkdir(parents=True)
    shutil.copyfile(a.guest_binary, guest)
    guest.chmod(0o755)
    for directory in ('input', 'output', 'work', 'tmp', 'proc', 'dev', 'etc'):
        (output / directory).mkdir(mode=0o755, exist_ok=True)
    (output / 'etc/passwd').write_text('sandbox:x:65532:65532:sandbox:/work:/nonexistent\n')
    (output / 'etc/group').write_text('sandbox:x:65532:\n')
    # Provenance is outside the guest and contains no copied configuration.
    (output.parent / (output.name + '-provenance.json')).write_text(json.dumps({
        'sourceImageDigest': a.source_image_digest,
        'allowedEntryPoints': ['/usr/bin/ffmpeg', '/usr/bin/ffprobe', '/opt/orafo/sandboxd'],
        'guestBinarySHA256': hashlib.sha256(guest.read_bytes()).hexdigest(),
        'copiedDependencies': manifest,
        'copiedImageConfiguration': False,
        'copiedProjectHomeEnvironmentCredentials': False,
    }, indent=2) + '\n')
    print(json.dumps({'files': len(manifest) + 3, 'guestRoot': str(output), 'sourceImageDigest': a.source_image_digest}))

if __name__ == '__main__':
    main()
