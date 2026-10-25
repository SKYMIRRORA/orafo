"""Allowlist an official trusted CPython dependency image; never copy its config.

The exported root contains the interpreter, stdlib/native dependencies, and
trusted static init only. It contains no shell, pip, site-packages, package
installer, home, project, image environment or credential configuration.
Run only on the trusted Linux launcher. ldd executes trusted dependency files.
"""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import subprocess


def resolve(root, virtual):
    parts, resolved, links = list(Path(virtual).parts[1:]), [], 0
    while parts:
        part = parts.pop(0)
        if part in ('', '.'):
            continue
        if part == '..':
            if not resolved:
                raise RuntimeError('dependency escaped root')
            resolved.pop()
            continue
        path = root.joinpath(*resolved, part)
        if path.is_symlink():
            links += 1
            if links > 40:
                raise RuntimeError('cyclic dependency')
            target = os.readlink(path)
            if target.startswith('/'):
                resolved = []
            parts = list(Path(target).parts[1:] if target.startswith('/') else Path(target).parts) + parts
        else:
            resolved.append(part)
    return root.joinpath(*resolved)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--source', required=True)
    parser.add_argument('--output', required=True)
    parser.add_argument('--guest-binary', required=True)
    args = parser.parse_args()
    source, output = Path(args.source).resolve(), Path(args.output).resolve()
    output.mkdir(mode=0o755, exist_ok=False)
    version = subprocess.check_output(['chroot', str(source), '/usr/local/bin/python3', '-I', '-S', '-c', 'import sys; print(f"{sys.version_info.major}.{sys.version_info.minor}")'], text=True).strip()
    libdir = source / 'usr/local/lib' / ('python' + version)
    excluded = {'site-packages', 'ensurepip', 'test', 'tests', 'idlelib', 'tkinter', 'turtledemo', '__pycache__'}
    files = {'/usr/local/bin/python3'}
    for root, dirs, names in os.walk(libdir):
        dirs[:] = [d for d in dirs if d not in excluded]
        for name in names:
            if not name.endswith(('.pyc', '.pyo')) and not name.startswith('_tkinter.'):
                files.add('/' + str((Path(root) / name).relative_to(source)))
    binaries = [p for p in files if p.endswith('.so') or p == '/usr/local/bin/python3']
    for binary in binaries:
        deps = subprocess.check_output(['chroot', str(source), '/usr/bin/ldd', binary], text=True)
        if 'not found' in deps:
            raise RuntimeError('unresolved Python dependency for ' + binary + ': ' + deps)
        files.update(re.findall(r'(/[^\s()]+)', deps))
    provenance = []
    for virtual in sorted(files):
        original = resolve(source, virtual)
        if not original.is_file():
            raise RuntimeError('nonregular dependency')
        dest = output / virtual.lstrip('/')
        dest.parent.mkdir(parents=True, exist_ok=True)
        shutil.copyfile(original, dest)
        dest.chmod(0o755 if virtual in binaries or '.so' in virtual else 0o644)
        provenance.append({'path': virtual, 'sha256': hashlib.sha256(dest.read_bytes()).hexdigest()})
    guest = output / 'opt/orafo/sandboxd'
    guest.parent.mkdir(parents=True)
    shutil.copyfile(args.guest_binary, guest)
    guest.chmod(0o755)
    for name in ('input', 'output', 'work', 'tmp', 'proc', 'dev', 'etc'):
        (output / name).mkdir(exist_ok=True)
    (output / 'etc/passwd').write_text('root:x:0:0:trusted-init:/nonexistent:/nonexistent\nsandbox:x:65532:65532:code:/work:/nonexistent\n')
    (output / 'etc/group').write_text('root:x:0:\nsandbox:x:65532:\n')
    (output.parent / 'python-rootfs-provenance.json').write_text(json.dumps({
        'pythonVersion': version, 'allowedEntrypoints': ['/opt/orafo/sandboxd', '/usr/local/bin/python3'],
        'guestBinarySHA256': hashlib.sha256(guest.read_bytes()).hexdigest(),
        'copiedDependencies': provenance, 'copiedImageConfig': False,
        'copiedShellPipSitePackagesHomeEnvironmentCredentials': False,
    }, indent=2) + '\n')


if __name__ == '__main__':
    main()
