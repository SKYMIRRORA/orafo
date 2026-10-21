"""Validate proposed contract schemas, routing and shape fixtures; no product calls."""
import json
import sys
from pathlib import Path
from collections import Counter
from jsonschema import Draft202012Validator, FormatChecker
from referencing import Registry, Resource

sys.stdout.reconfigure(encoding='utf-8')
ROOT=Path(__file__).resolve().parent.parent
OUT=ROOT/'contracts'
BASE='https://schemas.orafo.local/drama-agents-v1/'
def read(name): return json.loads((OUT/name).read_text(encoding='utf-8'))

def main():
    schemas={name:read(name) for name in ('common.schema.json','roles.schema.json','operations.schema.json')}
    registry=Registry(retrieve=lambda uri: (_ for _ in ()).throw(ValueError('offline schema missing: '+uri)))
    for name,schema in schemas.items():
        Draft202012Validator.check_schema(schema)
        registry=registry.with_resource(BASE+name,Resource.from_contents(schema))
    roles=read('roles.json'); tasks=read('tasks.json'); ops=read('operations.json'); rework=read('rework.json'); fixtures=read('fixtures.json')
    rolemap={r['roleId']:r for r in roles}; taskmap={t['taskType']:t for t in tasks}; opmap={o['operationId']:o for o in ops}
    assert len(rolemap)==len(roles)==14
    assert len(taskmap)==len(tasks) and len(opmap)==len(ops)
    assert all(r['profile']=='drama-agents-v1' and (ROOT/r['cardPath']).is_file() for r in roles)
    definitions=schemas['roles.schema.json']['$defs']
    for task in tasks:
        assert task['roleId'] in rolemap and task['reviewerRoleId'] in rolemap,task
        assert task['outputType'] in definitions and task['validatorIds'],task
        assert task['operationIds'] and len(set(task['operationIds']))==len(task['operationIds']),task
        for opid in task['operationIds']:
            assert opid in opmap and task['roleId'] in opmap[opid]['allowedRoles'],(task['taskType'],opid)
    for op in ops:
        assert '*' not in op['operationId'] and op['sideEffect'] in ('read','proposal','local_check','media_input'),op['operationId']
        assert op['allowedRoles'] and all(r in rolemap for r in op['allowedRoles']),op['operationId']
        for name in ('inputSchema','outputSchema'):
            wrapped={'$schema':'https://json-schema.org/draft/2020-12/schema','$id':BASE+'validation.schema.json',**op[name]}
            Draft202012Validator.check_schema(wrapped)
    for row in rework:
        assert row['code'] and row['fromRoleId'] in rolemap and row['toTaskType'] in taskmap,row
    validator=Draft202012Validator(schemas['roles.schema.json'],registry=registry,format_checker=FormatChecker())
    counts=Counter()
    for fixture in fixtures:
        task=taskmap[fixture['taskType']]
        assert fixture['roleId']==task['roleId'],fixture['name']
        envelope={'schemaVersion':1,'taskType':fixture['taskType'],'inputDigest':'a'*64,'payload':fixture['payload'],'unresolved':[]}
        errors=list(validator.iter_errors(envelope)); valid=not errors
        assert valid==fixture['expectedValid'],fixture['name']+': '+('; '.join(e.message[:300] for e in errors[:2]) or 'unexpectedly valid')
        counts[(fixture['roleId'],valid)]+=1
    for role in rolemap:
        assert counts[(role,True)]>=1 and counts[(role,False)]>=2,(role,counts)
    # A model cannot introduce undeclared authority into the result envelope.
    valid_fixture=next(f for f in fixtures if f['expectedValid'])
    injected={'schemaVersion':1,'taskType':valid_fixture['taskType'],'inputDigest':'a'*64,'payload':valid_fixture['payload'],'unresolved':[],'contractPassed':True}
    assert not validator.is_valid(injected)
    media_fixture=next(f for f in fixtures if f['expectedValid'] and isinstance(f['payload'],dict) and 'taskType' in f['payload'] and f['roleId']=='art')
    mismatched={'schemaVersion':1,'taskType':'art.asset_compare','inputDigest':'a'*64,'payload':media_fixture['payload'],'unresolved':[]}
    if media_fixture['payload']['taskType']=='art.asset_compare': mismatched['taskType']='art.asset_design'
    assert not validator.is_valid(mismatched)
    op_validator=Draft202012Validator(schemas['operations.schema.json'],registry=registry,format_checker=FormatChecker())
    assert not op_validator.is_valid({'operationId':'provider.dispatch','operationRevision':1,'inputDigest':'a'*64,'callId':'11111111-1111-4111-8111-111111111111','arguments':{}})
    preparation_schema={'$schema':schemas['roles.schema.json']['$schema'],'$id':BASE+'preparation-test.schema.json','$ref':'roles.schema.json#/$defs/MediaInputPreparation'}
    preparation_validator=Draft202012Validator(preparation_schema,registry=registry,format_checker=FormatChecker())
    sample_ref={'kind':'asset','id':'asset-1','revision':1,'digest':'a'*64}
    false_confirmation={'assetRef':sample_ref,'mediaKind':'image','status':'model_input_confirmed','coverage':'one image','limitations':[]}
    assert not preparation_validator.is_valid(false_confirmation)
    prepared={'assetRef':sample_ref,'mediaKind':'image','status':'prepared','coverage':'one image','limitations':[],'preparedInputRef':sample_ref}
    assert preparation_validator.is_valid(prepared)
    # Resolve every reference, including schemas not exercised by the shape fixtures.
    def walk(value,resolver):
        if isinstance(value,dict):
            if '$ref' in value:
                resolver.lookup(value['$ref'])
            for child in value.values(): walk(child,resolver)
        elif isinstance(value,list):
            for child in value: walk(child,resolver)
    for name,schema in schemas.items(): walk(schema,registry.resolver(BASE+name))
    print(json.dumps({'status':'passed_static_contracts_only','roles':len(roles),'tasks':len(tasks),'operations':len(ops),'reworkRoutes':len(rework),'shapeFixtures':len(fixtures),'negativeEnvelopeChecks':3,'mediaPreparationChecks':2,'productRuntimeTested':False,'creativeQualityTested':False},ensure_ascii=False))

if __name__=='__main__': main()
