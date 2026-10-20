import hashlib, json
from pathlib import Path
from jsonschema import Draft202012Validator, FormatChecker

root = Path(__file__).resolve().parents[2]
fixture_dir = root / '.local/frontend-work-context-compaction-20261005-v1/studio/src/fixtures/context-compaction'
api_path = root / '.local/backend-work-context-compaction-20261005-v1/openapi.json'
provenance = json.loads((fixture_dir / 'provenance.json').read_text(encoding='utf8'))
digest = lambda p: hashlib.sha256(p.read_bytes()).hexdigest()
assert digest(api_path) == provenance['openapiSha256']
api = json.loads(api_path.read_text(encoding='utf8'))
cases = []
for source in provenance['cases']:
    file = fixture_dir / Path(source['path']).name
    assert digest(file) == source['sha256']
    schema = {'$ref': '#/components/schemas/' + source['schema'], 'components': api['components']}
    errors = [str(e) for e in Draft202012Validator(schema, format_checker=FormatChecker()).iter_errors(json.loads(file.read_text(encoding='utf8')))]
    cases.append({'file':file.name,'schema':source['schema'],'sha256':digest(file),'passed':not errors,'errors':errors})
out = root / 'evidence/context-compaction-ui-20261005-v1/frontend-owned-v1'
out.mkdir(parents=True, exist_ok=True)
result={'schemaVersion':1,'passed':all(c['passed'] for c in cases),'producerSourceManifestSHA256':provenance['producerSourceManifestSha256'],'openapiSHA256':digest(api_path),'cases':cases}
with (out / 'wire-schema.json').open('x',encoding='utf8') as file: json.dump(result,file,ensure_ascii=False,indent=2)
print(json.dumps({'passed':result['passed'],'cases':len(cases),'sha256':digest(out/'wire-schema.json')}))
assert result['passed']
