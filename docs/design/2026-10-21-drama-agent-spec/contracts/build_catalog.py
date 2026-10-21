"""Build offline contract projections from the three authoring fragments."""
import json
import sys
from pathlib import Path

sys.stdout.reconfigure(encoding='utf-8')
ROOT = Path(__file__).resolve().parent.parent
OUT = ROOT / 'contracts'
BASE = 'https://schemas.orafo.local/drama-agents-v1/'
DRAFT = 'https://json-schema.org/draft/2020-12/schema'

def dump(name, data):
    (OUT / name).write_text(json.dumps(data, ensure_ascii=False, indent=2)+'\n', encoding='utf-8')

def externalize(value):
    if isinstance(value, list): return [externalize(v) for v in value]
    if not isinstance(value, dict): return value
    return {k: ('roles.schema.json'+v if k=='$ref' and v.startswith('#/$defs/') else externalize(v)) for k,v in value.items()}

def unique(rows, key):
    found = {}
    for row in rows:
        value = row[key]
        if value in found: raise ValueError('duplicate '+key+': '+value)
        found[value] = row
    return found

def build():
    pieces=[json.loads((ROOT/'fragments'/f'{name}.json').read_text(encoding='utf-8')) for name in ('producer','creative','media')]
    definitions={}
    for piece in pieces:
        for key,value in piece['definitions'].items():
            if key in definitions and definitions[key]!=value: raise ValueError('definition collision '+key)
            definitions[key]=value
    roles=[v for p in pieces for v in p['roles']]
    tasks=[v for p in pieces for v in p['tasks']]
    operations=[v for p in pieces for v in p['operations']]
    role_map=unique(roles,'roleId'); task_map=unique(tasks,'taskType'); op_map=unique(operations,'operationId')
    for role in roles:
        role['roleRevision']=1
        role['profile']='drama-agents-v1'
        role['cardPath']=role.pop('card',role.get('cardPath',f"roles/{role['roleId']}.md"))
    for task in tasks:
        if 'operationIds' not in task:
            raise ValueError('task requires explicit operationIds '+task['taskType'])
    reworks=[]
    for p in pieces:
        for row in p['rework']:
            reworks.append({'code':row.get('code',row.get('errorCode')),'fromRoleId':row.get('roleId','producer'),'toTaskType':row.get('toTaskType',row.get('targetTaskType')),'preserve':row.get('preserve',[]),'invalidate':row.get('invalidate',[]),'stopCondition':row.get('stopCondition','No automatic paid work; original gates apply.'),'recheckRule':row.get('recheck',row.get('recheckRule','see role card original finding recheck condition'))})
    fixtures=[v for p in pieces for v in p['fixtures']]
    role_results=[]
    for task in tasks:
        payload={'allOf':[{'$ref':'#/$defs/'+task['outputType']},{'properties':{'taskType':{'const':task['taskType']}}}]}
        role_results.append({'type':'object','properties':{'schemaVersion':{'const':1},'taskType':{'const':task['taskType']},'inputDigest':{'type':'string','pattern':'^[a-f0-9]{64}$'},'payload':payload,'unresolved':{'type':'array','items':{'type':'string','minLength':1}}},'required':['schemaVersion','taskType','inputDigest','payload','unresolved'],'additionalProperties':False})
    definitions['RoleResult']={'oneOf':role_results}
    dump('roles.schema.json',{'$schema':DRAFT,'$id':BASE+'roles.schema.json','$defs':definitions,'$ref':'#/$defs/RoleResult'})
    invocation=[]; result=[]
    for op in operations:
        op['inputSchema']=externalize(op['inputSchema']); op['outputSchema']=externalize(op['outputSchema'])
        invocation.append({'type':'object','properties':{'operationId':{'const':op['operationId']},'operationRevision':{'const':1},'inputDigest':{'type':'string','pattern':'^[a-f0-9]{64}$'},'callId':{'type':'string','format':'uuid'},'arguments':op['inputSchema']},'required':['operationId','operationRevision','inputDigest','callId','arguments'],'additionalProperties':False})
        result.append({'type':'object','properties':{'operationId':{'const':op['operationId']},'result':op['outputSchema']},'required':['operationId','result'],'additionalProperties':False})
    dump('operations.schema.json',{'$schema':DRAFT,'$id':BASE+'operations.schema.json','$defs':{'Invocation':{'oneOf':invocation},'SuccessResult':{'oneOf':result}},'$ref':'#/$defs/Invocation'})
    for name,value in [('roles',roles),('tasks',tasks),('operations',operations),('rework',reworks),('fixtures',fixtures)]:
        dump(name+'.json',value)
    lines=['# 工具与任务索引','','R-1021-07，只定规则。由 `contracts/build_catalog.py` 从 fragments 生成；修改来源后重建，不手改本页。目录中操作均为拟新增领域工具，源码现有能力与缺口见 [接入与存储](02-接入与存储.md)。','','## 机器合同','','`common.schema.json` 定义共享引用/时基/交接；`roles.schema.json` 按 taskType 选择封闭 payload；`operations.schema.json` 按 operationId 选择封闭 arguments/result。`operations.json` 的相对 $ref 以 contracts 目录为基准。公共 ToolInvocation/ToolReceipt 是审计壳，动态 arguments/result 必须再过具体操作 schema，不能单独作为准入验证。','','运行 `python docs/design/2026-10-21-drama-agent-spec/contracts/build_catalog.py` 后，运行同目录 `verify.py`。只使用本机 schema，无在线解析。','','## 任务绑定','','| taskType | roleId | 输出类型 | 独立复核岗位 | validatorIds |','| --- | --- | --- | --- | --- |']
    for t in tasks:
        lines.append('| '+ ' | '.join([t['taskType'],t['roleId'],t['outputType'],t['reviewerRoleId'],', '.join(t['validatorIds'])])+' |')
    lines+=['','复核岗位必须使用另一真实任务/generation；同岗位可以由不同任务承担，但作者不能签自己的语义复验。任务级 operationIds 在 tasks.json，服务端再与角色、当前 generation、模型能力和权限取交集。','','## 操作输入输出','','| operationId | 副作用 | 允许岗位 | 输入字段 | 输出定位 |','| --- | --- | --- | --- | --- |']
    for op in operations:
        inp=op['inputSchema']; out=op['outputSchema']
        fields=', '.join(inp.get('properties',{})) or inp.get('$ref','see schema')
        output=out.get('$ref') or ', '.join(out.get('properties',{})) or 'oneOf; see schema'
        lines.append('| '+' | '.join([op['operationId'],op['sideEffect'],', '.join(op['allowedRoles']),fields,output])+' |')
    lines+=['','所有调用先保存 callId、operationRevision、inputDigest、参数摘要与原回执。同键同参回原结果，异参拒绝；只有确定性无副作用计算可本地重算。报价/prepare 不等于确认/派发。局部检查不得暗含未批准模型调用。完整字段类型、required、枚举和错误路由分别见 operations.json、roles.schema.json 与 rework.json。','','## 返工目录','','| code | 来源岗位 | 目标 taskType |','| --- | --- | --- |']
    for r in reworks: lines.append(f"| {r['code']} | {r['fromRoleId']} | {r['toTaskType']} |")
    (ROOT/'03-工具与任务索引.md').write_text('\n'.join(lines)+'\n',encoding='utf-8')
    print(json.dumps({'roles':len(roles),'tasks':len(tasks),'operations':len(operations),'rework':len(reworks),'fixtures':len(fixtures)},ensure_ascii=False))

if __name__=='__main__': build()
