"""Fingerprint installed distribution records; no model import or network."""
import hashlib
import importlib.metadata
import json
import pathlib
import platform
import sys


def fingerprint():
    packages = []
    for dist in importlib.metadata.distributions():
        record = dist.read_text('RECORD') or ''
        packages.append({
            'name': dist.metadata['Name'],
            'version': dist.version,
            'recordSha256': hashlib.sha256(record.encode()).hexdigest(),
        })
    return {'python': platform.python_version(), 'packages': sorted(packages, key=lambda p: p['name'].lower())}


if __name__ == '__main__':
    if len(sys.argv) != 3 or sys.argv[1] != '--write':
        raise SystemExit('Use --write /absolute/runtime-manifest.json')
    target = pathlib.Path(sys.argv[2])
    if not target.is_absolute():
        raise SystemExit('Absolute manifest path required')
    target.write_text(json.dumps(fingerprint(), sort_keys=True, separators=(',', ':'))+'\n')
