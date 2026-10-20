import hashlib
import json
import zipfile
from datetime import datetime, timezone
from pathlib import Path

root = Path(__file__).resolve().parent.parent
out = root / 'evidence/go-backend-recovery-20261013-v1'
sources = [
    root / 'backend',
    *[root / '.local' / name for name in [
        'backend-work-product-creative-matrix-20261011-v1',
        'backend-work-storyboard-grid-method-20261011-v1',
        'backend-work-music-mv-arrangement-20261011-v1',
        'backend-work-graphic-motion-anchors-20261011-v1',
    ]],
]
archive = out / 'recovered-go-sources.zip'
manifest_path = out / 'archive-manifest.json'
assert not archive.exists() and not manifest_path.exists()
rows, directories = [], []
for source in sources:
    assert (source / 'go.mod').is_file() and (source / 'go.sum').is_file()
    files = sorted(p for p in source.rglob('*') if p.is_file())
    for p in files:
        assert not p.is_symlink()
        assert not any(x in ['node_modules', '.git'] for x in p.relative_to(source).parts)
        assert p.name != '.env' and not p.name.startswith('.env.') and not p.name.endswith('.cookie')
    directories.append({'source': source.relative_to(root).as_posix(), 'files': len(files), 'goFiles': sum(p.suffix == '.go' for p in files)})
    rows.extend((p, source.name + '/' + p.relative_to(source).as_posix()) for p in files)
manifest = {'timestamp': datetime.now(timezone.utc).isoformat(), 'sources': directories, 'files': []}
with zipfile.ZipFile(archive, 'x', compression=zipfile.ZIP_DEFLATED, compresslevel=6) as z:
    for p, name in rows:
        data = p.read_bytes()
        z.writestr(name, data)
        manifest['files'].append({'path': name, 'bytes': len(data), 'sha256': hashlib.sha256(data).hexdigest()})
with zipfile.ZipFile(archive) as z:
    assert len(z.namelist()) == len(manifest['files'])
    for row in manifest['files']:
        data = z.read(row['path'])
        assert len(data) == row['bytes'] and hashlib.sha256(data).hexdigest() == row['sha256']
manifest_path.write_text(json.dumps(manifest, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
result = {'passed': True, 'archive': archive.relative_to(root).as_posix(), 'archiveSHA256': hashlib.sha256(archive.read_bytes()).hexdigest(), 'archiveBytes': archive.stat().st_size, 'sources': directories, 'totalFiles': len(rows), 'allArchivedHashesVerified': True, 'unmergedFeaturesKeptSeparate': True}
(out / 'archive-result.json').write_text(json.dumps(result, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
print(json.dumps(result))
