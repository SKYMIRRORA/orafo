import { readFile, writeFile, mkdir, access } from 'node:fs/promises'
import { createHash } from 'node:crypto'
import { fileURLToPath } from 'node:url'
import path from 'node:path'
import { isHomeOnlyReference } from './lib/feature-reference-policy.mjs'

const root = fileURLToPath(new URL('../', import.meta.url))
// Source identity survives Git's Windows CRLF checkout conversion. Content and
// JSON string values remain exact; only file line endings are normalized.
const readText = async filename => (await readFile(filename, 'utf8')).replace(/\r\n/g, '\n')
const output = path.join(root, 'docs/design/feature-progress')
const generatedFiles = ['index.html', 'snapshot.json', '工程脑图.md', '功能细项.md']
const templatePath = 'scripts/templates/feature-progress.html'
const sourceSpecs = [
  ['docs/design/2026-10-需求台账.md', '现行需求、改口与进度前进'],
  ['docs/design/2026-10-20-module-progress.md', '各模块五档进度'],
  ['docs/design/2026-10-19-features-and-progress.md', '对象、记录与闸门'],
  ['docs/design/需求与进度规范.md', '需求更新规范'],
  ['docs/design/2026-10-20-feature-progress-module.md', '本模块设计'],
  ['README.md', '工程使用说明'],
  ['CLAUDE.md', '协作要求'],
  ['AGENTS.md', '代理协作要求'],
  ['docs/design/feature-progress-plan.json', '脑图层级、建议优先级与依赖设计'],
  ['docs/superpowers/specs/2026-10-13-orafo-v1-design.md', 'R1–R6和M0–M4既定交付顺序'],
  ['docs/design/2026-10-20-novel-to-drama.md', '小说全书到整剧建设顺序'],
  ['docs/design/feature-details-foundation.json', '基础、生成、助手与运营操作细项'],
  ['docs/design/feature-details-production.json', '图文、短剧、画布与素材操作细项'],
  ['docs/design/feature-details-future.json', '后续专业能力与范围细项'],
]
const progressLevels = ['能走', '有边界', '库里有', '只定规则', '不做']
const digest = text => createHash('sha256').update(text).digest('hex')
const plain = text => text.replace(/\[([^\]]+)\]\([^)]+\)/g, '$1').replace(/`/g, '').replace(/\*\*/g, '').replace(/\\\|/g, '|').trim()
const cells = line => line.trim().replace(/^\|/, '').replace(/\|$/, '').split(/(?<!\\)\|/).map(plain)
const ids = text => [...new Set(text.match(/R-\d{4}-\d{2,}/g) || [])]
const needsSync = id => {
  const [, day, sequence] = /^R-(\d{4})-(\d+)$/.exec(id)
  return Number(day) > 1020 || Number(day) === 1020 && Number(sequence) >= 12
}
const location = (sourcePath, line) => ({ path: sourcePath, line: line + 1 })

function readLedger(content, sourcePath) {
  const requirements = [], changes = [], advances = []
  let section = '', group = ''
  content.split(/\r?\n/).forEach((line, index) => {
    if (line.startsWith('## ')) section = line.slice(3).trim()
    if (line.startsWith('### ')) group = line.slice(4).trim()
    if (!line.startsWith('|')) return
    const row = cells(line), source = location(sourcePath, index)
    if (section === '现行要求' && /^R-\d{4}-\d{2,}$/.test(row[0])) {
      if (row.length === 2 && group === '明确不做') {
        requirements.push({ id: row[0], date: `${row[0].slice(2, 4)}-${row[0].slice(4, 6)}`, group, requirement: row[1], progress: '不做', review: null, boundary: '改变范围后才能实施。', source })
      } else {
        if (row.length !== 5) throw new Error(`需求行列数错误：${sourcePath}:${index + 1}`)
        if (!progressLevels.includes(row[3]) && row[3] !== '待评阅') throw new Error(`非法需求进度：${row[0]} ${row[3]}`)
        requirements.push({ id: row[0], date: row[1], group, requirement: row[2], progress: row[3] === '待评阅' ? null : row[3], review: row[3] === '待评阅' ? '待评阅' : null, boundary: row[4], source })
      }
    }
    if (section === '变更' && /^\d{2}-\d{2}$/.test(row[0]) && row.length === 5) changes.push({ date: row[0], oldIds: row[1], oldDecision: row[2], newDecision: row[3], newIds: row[4], source })
    if (section === '进度前进' && /^\d{2}-\d{2}$/.test(row[0]) && row.length === 4) advances.push({ date: row[0], ids: row[1], change: row[2], boundary: row[3], source })
  })
  return { requirements, changes, advances }
}

function readModules(content, sourcePath) {
  const modules = []
  let group = ''
  content.split(/\r?\n/).forEach((line, index) => {
    if (line.startsWith('## ')) group = line.slice(3).trim()
    if (line.startsWith('|')) {
      const row = cells(line), source = location(sourcePath, index)
      if (row[0] === '模块' || /^[- :]+$/.test(row[0])) return
      if (row.length === 4 && group) {
        if (!progressLevels.includes(row[1])) throw new Error(`非法模块进度：${sourcePath}:${index + 1}`)
        modules.push({ group, name: row[0], progress: row[1], now: row[2], boundary: row[3], requirementIds: ids(line), source, kind: 'module' })
      } else if (row.length === 3 && group === '库里有接口，页面不当交付') {
        // The original table mixes real migrations with rules-only entries. Never infer a level.
        modules.push({ group: '未开页面的能力', name: row[0], progress: null, now: row[1], boundary: row[2], requirementIds: ids(line), source, kind: 'unrated' })
      }
    } else if (group === '明确不做' && line.startsWith('所有权移交')) {
      line.split('。')[0].split('、').forEach(name => modules.push({ group, name, progress: '不做', now: '当前范围明确不做。', boundary: '先改变范围，才能实施。', requirementIds: [], source: location(sourcePath, index), kind: 'excluded' }))
    }
  })
  return modules.map(item => ({ key: digest(`${item.kind}:${item.group}:${item.name}`).slice(0, 16), ...item }))
}

function buildRoadmap(plan, modules, requirements) {
  const unique = (items, label) => {
    const values = new Set()
    for (const item of items) {
      if (!item.id || values.has(item.id)) throw new Error(`${label}编号为空或重复：${item.id}`)
      values.add(item.id)
    }
    return values
  }
  if (plan.schemaVersion !== 1) throw new Error('脑图配置版本不支持。')
  const groupIds = unique(plan.groups, '大模块'), priorityIds = unique(plan.priorities, '优先级'), phaseIds = unique(plan.phases, '阶段')
  unique(plan.dependencies, '依赖')
  const sourceGroups = new Map(), defaults = new Map(), overrides = new Map(), moduleNames = new Map()
  for (const group of plan.groups) for (const sourceGroup of group.sourceGroups) {
    if (sourceGroups.has(sourceGroup)) throw new Error(`原模块分组重复归属：${sourceGroup}`)
    sourceGroups.set(sourceGroup, group.id)
  }
  for (const item of plan.defaults) {
    if (defaults.has(item.sourceGroup)) throw new Error(`阶段默认配置重复：${item.sourceGroup}`)
    defaults.set(item.sourceGroup, item)
  }
  for (const module of modules) {
    if (moduleNames.has(module.name)) throw new Error(`脑图模块同名，需明确身份：${module.name}`)
    moduleNames.set(module.name, module)
  }
  for (const item of plan.overrides) {
    if (!moduleNames.has(item.name)) throw new Error(`脑图覆盖项不存在：${item.name}`)
    if (overrides.has(item.name)) throw new Error(`脑图覆盖项重复：${item.name}`)
    overrides.set(item.name, item)
  }
  const requirementMap = new Map(requirements.map(item => [item.id, item]))
  const assignments = modules.map(module => {
    const groupId = sourceGroups.get(module.group)
    const item = { ...defaults.get(module.group), ...overrides.get(module.name) }
    if (!groupIds.has(groupId) || !priorityIds.has(item.priorityId) || !phaseIds.has(item.phaseId) || !item.reason) throw new Error(`脑图分组、优先级或阶段未完整登记：${module.name}`)
    if (module.kind === 'excluded' && (item.priorityId !== 'out' || item.phaseId !== 'out')) throw new Error(`明确不做不能排期：${module.name}`)
    return { moduleKey: module.key, groupId, priorityId: item.priorityId, phaseId: item.phaseId, reason: item.reason, dates: module.requirementIds.map(id => requirementMap.get(id)).filter(Boolean).map(item => ({ id: item.id, date: `2026-${item.date}`, source: item.source })) }
  })
  const dependencies = plan.dependencies.map(item => {
    const from = moduleNames.get(item.from), to = moduleNames.get(item.to)
    if (!from || !to || from === to || !['required', 'sequence'].includes(item.type) || !item.reason || !item.source?.path || !Number.isInteger(item.source.line) || item.source.line < 1) throw new Error(`依赖端点、类型或依据非法：${item.id}`)
    if (from.kind === 'excluded' || to.kind === 'excluded') throw new Error(`依赖不能把范围外能力排入实施：${item.id}`)
    return { id: item.id, fromKey: from.key, toKey: to.key, type: item.type, reason: item.reason, source: item.source }
  })
  const adjacency = new Map(modules.map(item => [item.key, []]))
  for (const edge of dependencies) adjacency.get(edge.fromKey).push(edge.toKey)
  const active = new Set(), visited = new Set()
  const visit = key => {
    if (active.has(key)) throw new Error('依赖图存在循环，请核对关系类型与方向。')
    if (visited.has(key)) return
    active.add(key)
    for (const next of adjacency.get(key)) visit(next)
    active.delete(key); visited.add(key)
  }
  for (const module of modules) visit(module.key)
  const historyMap = new Map()
  for (const item of requirements) {
    const date = `2026-${item.date}`
    if (!historyMap.has(date)) historyMap.set(date, [])
    historyMap.get(date).push(item.id)
  }
  const history = [...historyMap].sort(([a], [b]) => a.localeCompare(b)).map(([date, requirementIds]) => ({ date, requirementIds }))
  return { notice: plan.notice, priorities: plan.priorities, phases: plan.phases, groups: plan.groups, assignments, dependencies, history, source: plan.source }
}

async function buildDetails(contents, modules) {
  const names = new Map(modules.map(item => [item.name, item]))
  const detailMap = new Map(), dependencies = [], covered = new Set(), sourceCache = new Map(contents), extraSources = []
  const fields = ['inputs', 'outputs', 'preconditions', 'acceptance']
  for (const [catalogPath] of sourceSpecs.filter(([file]) => file.includes('/feature-details-'))) {
    const catalog = JSON.parse(contents.get(catalogPath))
    if (catalog.schemaVersion !== 1 || !Array.isArray(catalog.items)) throw new Error(`细项目录格式不支持：${catalogPath}`)
    for (const item of catalog.items) {
      if (!/^D-[A-Z]+-\d{3,}$/.test(item.id) || detailMap.has(item.id)) throw new Error(`细项编号非法或重复：${item.id}`)
      const parent = names.get(item.parentName)
      if (!parent) throw new Error(`细项所属模块不存在：${item.id} → ${item.parentName}`)
      if (!Object.hasOwn(item, 'progress') || item.progress !== null && !progressLevels.includes(item.progress)) throw new Error(`细项必须有独立五档或明确留空：${item.id}`)
      if (parent.kind === 'excluded' && item.progress !== '不做') throw new Error(`排除范围的细项不能视为已开放：${item.id}`)
      for (const field of ['title', 'intent', 'boundary']) if (typeof item[field] !== 'string' || !item[field].trim()) throw new Error(`细项缺少${field}：${item.id}`)
      for (const field of fields) if (!Array.isArray(item[field]) || !item[field].length || item[field].some(value => typeof value !== 'string' || !value.trim())) throw new Error(`细项缺少有效${field}：${item.id}`)
      if (!item.source?.path || !Number.isInteger(item.source.line) || item.source.line < 1) throw new Error(`细项来源缺失：${item.id}`)
      const absolute = path.resolve(root, item.source.path)
      if (path.relative(root, absolute).startsWith('..') || path.isAbsolute(path.relative(root, absolute))) throw new Error(`细项来源超出工程目录：${item.id}`)
      if (!sourceCache.has(item.source.path)) {
        const content = await readText(absolute)
        sourceCache.set(item.source.path, content)
        extraSources.push({ path: item.source.path, label: '操作细项引用依据', sha256: digest(content) })
      }
      const sourceLines = sourceCache.get(item.source.path).split(/\r?\n/)
      const source = { ...item.source }
      if (source.anchor !== undefined) {
        if (typeof source.anchor !== 'string' || !source.anchor.trim()) throw new Error(`细项来源原文锚点为空：${item.id}`)
        if (sourceLines[source.line - 1]?.trim() !== source.anchor) {
          const matches = sourceLines.flatMap((line, index) => line.trim() === source.anchor ? [index + 1] : [])
          if (matches.length !== 1) throw new Error(`细项来源原文已改变或定位不唯一，须重新核对：${item.id}`)
          source.line = matches[0]
        }
      }
      if (source.line > sourceLines.length) throw new Error(`细项来源行号失效：${item.id}`)
      const sourceLine = sourceLines[source.line - 1].trim()
      if (!sourceLine || /^\|[\s:|-]+\|$/.test(sourceLine)) throw new Error(`细项来源落在空行或表格分隔线：${item.id}`)
      const detail = { ...item, source, parentKey: parent.key, basis: item.basis || '按所引资料拆解，未代表本轮重新完成业务验收', sourceExcerpt: sourceLine, catalogPath }
      detailMap.set(item.id, detail)
      covered.add(parent.key)
      for (const relation of item.relations || []) {
        if (!['required', 'sequence'].includes(relation.type) || !relation.reason?.trim()) throw new Error(`细项依赖缺少有效类型或理由：${item.id}`)
        dependencies.push({ fromId: item.id, toId: relation.targetId, type: relation.type, reason: relation.reason, source })
      }
    }
  }
  for (const parent of modules) if (!covered.has(parent.key)) throw new Error(`模块尚未拆到具体操作：${parent.name}`)
  const outgoing = new Map([...detailMap.keys()].map(id => [id, []]))
  const edgeIds = new Set()
  for (const relation of dependencies) {
    if (!detailMap.has(relation.toId) || relation.fromId === relation.toId) throw new Error(`细项依赖端点非法：${relation.fromId} → ${relation.toId}`)
    const identity = relation.fromId + ':' + relation.toId
    if (edgeIds.has(identity)) throw new Error(`细项依赖重复：${identity}`)
    edgeIds.add(identity)
    outgoing.get(relation.fromId).push(relation.toId)
  }
  const active = new Set(), visited = new Set()
  const visit = id => {
    if (active.has(id)) throw new Error('细项依赖存在循环，请区分操作定义与单次工作流。')
    if (visited.has(id)) return
    active.add(id)
    for (const next of outgoing.get(id)) visit(next)
    active.delete(id); visited.add(id)
  }
  for (const id of detailMap.keys()) visit(id)
  const details = [...detailMap.values()]
  return { details, detailDependencies: dependencies, detailStats: { total: details.length, moduleCount: modules.length, coveredModules: covered.size, unrated: details.filter(item => item.progress === null).length }, extraSources }
}

function roadmapMarkdown(data) {
  const { roadmap, modules } = data
  const label = text => String(text).replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/[\r\n]+/g, ' ')
  const cell = text => String(text).replace(/\|/g, '\\|').replace(/[\r\n]+/g, ' ')
  const assigned = new Map(roadmap.assignments.map(item => [item.moduleKey, item]))
  const moduleMap = new Map(modules.map(item => [item.key, item]))
  const nodeIds = new Map(modules.map((item, index) => [item.key, `f${index}`]))
  const phaseMap = new Map(roadmap.phases.map(item => [item.id, item]))
  const sourceLink = source => `[${source.path}:${source.line}](../../../${source.path})`
  const lines = ['# ORAFO 工程脑图', '', `生成时间 ${data.generatedAt}。全量 ${modules.length} 条模块及范围记录，${data.requirements.length} 条现行需求。`, '', roadmap.notice, '', '分类、重要度和阶段不会改写原文五档。以下分组节点不计作新增功能。', '', '## 大模块 → 小模块 → 具体记录', '', '```mermaid', 'mindmap', '  root((ORAFO 工程))']
  for (const group of roadmap.groups) {
    lines.push(`    ${group.id}["${label(group.label)}"]`)
    const children = modules.filter(item => assigned.get(item.key).groupId === group.id)
    for (const sourceGroup of group.sourceGroups) {
      const items = children.filter(item => item.group === sourceGroup)
      if (!items.length) continue
      lines.push(`      sg${nodeIds.get(items[0].key)}["${label(sourceGroup)}"]`)
      for (const item of items) {
        lines.push(`        ${nodeIds.get(item.key)}["${label(item.name)}｜${label(item.progress || '原文待核对')}"]`)
        for (const detail of data.details.filter(detail => detail.parentKey === item.key)) lines.push(`          ${detail.id.replaceAll('-', '_')}["${label(detail.title)}｜${label(detail.progress || '未逐项核对')}"]`)
      }
    }
  }
  lines.push('```', '', '## 时间顺序', '', '以下箭头表示已定交付顺序，不表示每对模块都有技术硬依赖。每一版全部验收通过才开下一版；没有开始日、结束日或工期承诺。', '', '```mermaid', 'flowchart LR', '  M0["R1 / M0 打通"] --> M1["M1 单卡生成"] --> M2["M2 图文"] --> M3["M3 短剧视听"] --> M4["M4 收尾"]', '  M4 --> G["R1 全部验收通过"] --> R2["R2 商品与角色"] --> R3["R3 拉片与再剪"] --> R4["R4 漫画、MV、包装"] --> R5["R5 课程、游戏、系列"] --> R6["R6 平台与专业深度"]', '  SP["单独授权专项，独立验收"]', '  NOVEL["小说新增规划，插入版本未定"]', '```', '', '| 阶段归属建议 | 条目数 | 边界 |', '| --- | ---: | --- |')
  for (const phase of roadmap.phases) lines.push(`| ${cell(phase.version + ' / ' + phase.label)} | ${roadmap.assignments.filter(item => item.phaseId === phase.id).length} | ${cell(phase.note)} |`)
  lines.push('', '### 实际需求提出日', '', '下表是台账提出日，不是上线日、开工日或完工日。无显式需求关联的功能不猜日期。', '', '| 提出日 | 需求编号 |', '| --- | --- |')
  for (const item of roadmap.history) lines.push(`| ${item.date} | ${item.requirementIds.join('、')} |`)
  lines.push('', '## 重要程度建议', '', '| 建议级别 | 条目数 | 依据 |', '| --- | ---: | --- |')
  for (const priority of roadmap.priorities) lines.push(`| ${cell(priority.label)} | ${roadmap.assignments.filter(item => item.priorityId === priority.id).length} | ${cell(priority.meaning)} |`)
  lines.push('', '### 每条记录的阶段与重要度依据', '', '| 原记录 | 原文进度 | 建议重要度 | 建议阶段 | 关联需求提出日 | 建议依据 | 原文 |', '| --- | --- | --- | --- | --- | --- | --- |')
  for (const item of modules) {
    const assignment = assigned.get(item.key)
    lines.push(`| ${cell(item.name)} | ${item.progress || '原文待核对'} | ${assignment.priorityId === 'out' ? '范围外' : assignment.priorityId} | ${cell(phaseMap.get(assignment.phaseId).label)} | ${assignment.dates.map(item => item.date + ' ' + item.id).join('、') || '未记录'} | ${cell(assignment.reason)} | ${sourceLink(item.source)} |`)
  }
  lines.push('', '## 关键依赖', '', '实线为有依据的硬前置，虚线为流程或建设顺序建议。只显示已登记关系；未连接不表示没有依赖。边上的具体前提和未完成门禁请读下表。', '', '```mermaid', 'flowchart LR')
  const dependencyNodes = new Set(roadmap.dependencies.flatMap(item => [item.fromKey, item.toKey]))
  for (const key of dependencyNodes) lines.push(`  ${nodeIds.get(key)}["${label(moduleMap.get(key).name)}"]`)
  for (const edge of roadmap.dependencies) lines.push(`  ${nodeIds.get(edge.fromKey)} ${edge.type === 'required' ? '-->|硬前置|' : '-.->|流程建议|'} ${nodeIds.get(edge.toKey)}`)
  lines.push('```', '', '| 前置 → 后续 | 类型 | 理由与边界 | 来源 |', '| --- | --- | --- | --- |')
  for (const edge of roadmap.dependencies) lines.push(`| ${cell(moduleMap.get(edge.fromKey).name + ' → ' + moduleMap.get(edge.toKey).name)} | ${edge.type === 'required' ? '硬前置' : '流程建议'} | ${cell(edge.reason)} | ${sourceLink(edge.source)} |`)
  lines.push('', '## 继续查看具体操作', '', `已拆解 ${data.detailStats.total} 条操作细项，覆盖 ${data.detailStats.coveredModules}/${data.detailStats.moduleCount} 条模块记录，其中 ${data.detailStats.unrated} 条尚未逐项核定进度。`, '', '每项的目的、输入、输出、前置条件、验收标准、当前缺口与细项依赖见[功能细项](功能细项.md)。', '', '状态正文仍以需求台账、模块进度和操作来源为准；本文件由 features:build 生成，不直接手改。', '')
  return lines.join('\n')
}

function detailsMarkdown(data) {
  const cell = text => String(text).replace(/\|/g, '\\|').replace(/[\r\n]+/g, ' ')
  const detailMap = new Map(data.details.map(item => [item.id, item]))
  const assignments = new Map(data.roadmap.assignments.map(item => [item.moduleKey, item]))
  const lines = ['# ORAFO 功能操作细项', '', `生成时间 ${data.generatedAt}。${data.detailStats.total} 条操作细项，覆盖 ${data.detailStats.coveredModules}/${data.detailStats.moduleCount} 条模块记录。`, '', '细项进度由自身来源独立记录，不继承父模块。未逐项核对不是第六档进度。完成标准是核查条件，不代表已经通过。后续能力条目是规划拆解，不能当作已实现。', '', '[返回脑图](工程脑图.md)', '']
  for (const group of data.roadmap.groups) {
    lines.push(`## ${group.label}`, '')
    for (const module of data.modules.filter(item => assignments.get(item.key).groupId === group.id)) {
      lines.push(`### ${module.name}`, '', `模块原文进度 ${module.progress || '原文待核对'}。当前边界 ${module.boundary}`, '')
      for (const item of data.details.filter(item => item.parentKey === module.key)) {
        lines.push(`#### ${item.id} ${item.title}`, '', `细项进度 **${item.progress || '未逐项核对'}**。依据类别 ${item.basis}。`, '', '| 核对项 | 内容 |', '| --- | --- |', `| 用户目的 | ${cell(item.intent)} |`)
        for (const [field, label] of [['inputs', '输入'], ['outputs', '结果'], ['preconditions', '前置条件'], ['acceptance', '完成标准']]) lines.push(`| ${label} | ${item[field].map(cell).join('；')} |`)
        lines.push(`| 当前边界 | ${cell(item.boundary)} |`, '', `来源 [${item.source.path}:${item.source.line}](../../../${item.source.path})。`, '')
        const incoming = data.detailDependencies.filter(edge => edge.toId === item.id)
        const outgoing = data.detailDependencies.filter(edge => edge.fromId === item.id)
        if (!incoming.length && !outgoing.length) lines.push('细项依赖尚未登记，不表示该操作没有前置条件。', '')
        for (const [label, relations, field] of [['上游', incoming, 'fromId'], ['后续', outgoing, 'toId']]) for (const edge of relations) {
          const related = detailMap.get(edge[field])
          lines.push(`${label} ${related.id} ${related.title}（${edge.type === 'required' ? '硬前置' : '流程/建设顺序'}）。${edge.reason}`, '')
        }
      }
    }
  }
  lines.push('本文件由 features:build 生成，不直接手改；新增、改名或改变状态时，同次工作更新原文与对应细项目录再生成检查。', '')
  return lines.join('\n')
}

async function main() {
  const check = process.argv.includes('--check')
  if (process.argv.slice(2).some(arg => arg !== '--check')) throw new Error('用法：node scripts/feature-progress.mjs [--check]')
  const contents = new Map(await Promise.all(sourceSpecs.map(async ([sourcePath]) => [sourcePath, await readText(path.join(root, sourcePath))])))
  const sources = sourceSpecs.map(([sourcePath, label]) => ({ path: sourcePath, label, sha256: digest(contents.get(sourcePath)) }))
  const ledgerPath = sourceSpecs[0][0], modulePath = sourceSpecs[1][0]
  const ledger = readLedger(contents.get(ledgerPath), ledgerPath)
  const modules = readModules(contents.get(modulePath), modulePath)
  const roadmap = buildRoadmap(JSON.parse(contents.get('docs/design/feature-progress-plan.json')), modules, ledger.requirements)
  const { details, detailDependencies, detailStats, extraSources } = await buildDetails(contents, modules)
  sources.push(...extraSources)
  if (!ledger.requirements.length || !modules.length || !ledger.changes.length || !ledger.advances.length) throw new Error('来源结构未识别完整，停止生成。')
  const seen = new Set()
  for (const item of ledger.requirements) {
    if (seen.has(item.id)) throw new Error(`需求编号重复：${item.id}`)
    seen.add(item.id)
  }
  const moduleKeys = new Set()
  for (const item of modules) {
    if (moduleKeys.has(item.key)) throw new Error(`模块名称重复：${item.group}/${item.name}`)
    moduleKeys.add(item.key)
    for (const id of item.requirementIds) if (!seen.has(id)) throw new Error(`模块关联的需求不存在：${item.name} → ${id}`)
  }
  // New requirements use the agreed lightweight sync gate. Earlier history remains visible as gaps.
  for (const item of ledger.requirements.filter(item => needsSync(item.id))) {
    for (const sourcePath of ['README.md', 'CLAUDE.md', 'AGENTS.md']) {
      if (!contents.get(sourcePath).includes(item.id)) throw new Error(`${item.id} 未同步到 ${sourcePath}`)
    }
    if (!modules.some(module => module.requirementIds.includes(item.id))) throw new Error(`${item.id} 未关联到模块进度`)
  }
  // Source links stay strict. Runtime references are portable metadata; this
  // projection does not attest to the presence or contents of their originals.
  const homeOnlyReferences = new Set()
  for (const [sourcePath, content] of contents) {
    if (!sourcePath.startsWith('docs/design/')) continue
    for (const match of content.matchAll(/\[[^\]]*\]\(([^)]+)\)/g)) {
      const target = match[1].split('#')[0]
      if (!target || /^[a-z][a-z\d+.-]*:/i.test(target)) continue
      const absolute = path.resolve(path.dirname(path.join(root, sourcePath)), decodeURIComponent(target))
      if (path.relative(root, absolute).startsWith('..') || path.isAbsolute(path.relative(root, absolute))) throw new Error(`文档链接超出工程目录：${sourcePath}`)
      // Only these exact generated files are validated by the artifact comparison below.
      if (generatedFiles.some(name => absolute === path.join(output, name))) continue
      const relative = path.relative(root, absolute).split(path.sep).join('/')
      if (isHomeOnlyReference(relative)) {
        homeOnlyReferences.add(relative)
        continue
      }
      await access(absolute)
    }
  }
  for (const reference of [roadmap.source, ...roadmap.dependencies.map(edge => edge.source)]) {
    const absolute = path.resolve(root, reference.path)
    if (path.relative(root, absolute).startsWith('..') || path.isAbsolute(path.relative(root, absolute))) throw new Error('脑图来源超出工程目录。')
    const content = contents.get(reference.path) ?? await readText(absolute)
    if (!Number.isInteger(reference.line) || reference.line < 1 || reference.line > content.split(/\r?\n/).length) throw new Error(`脑图来源行号失效：${reference.path}:${reference.line}`)
  }
  const missing = modules.filter(item => item.kind === 'module' && !item.requirementIds.length)
  const unrated = modules.filter(item => item.kind === 'unrated')
  const review = ledger.requirements.filter(item => item.review)
  const checks = [
    { title: '历史功能待补需求关联', detail: '仅承认原文明确写出的编号；没有按名字猜关联。', count: missing.length, level: 'warning' },
    { title: '未开页面的能力待核定五档', detail: '原表混有迁移、接口和规格，逐项保留原文，未统一算作“库里有”。', count: unrated.length, level: 'warning' },
    { title: '视觉评阅与功能进度待分列', detail: '旧需求仅写“待评阅”的，保留原文，五档留空等待核对。', count: review.length, level: 'warning' },
    { title: '当前是文档快照', detail: '不表示运行中的服务或已发布版本；完整功能拆分和历史关联仍需继续整理。', count: 0, level: 'info' },
    { title: '运行资料原件另核', detail: '按R-1021-11登记家里数据目录的链接，不要求副本随Git存在。这里未核对原件位置、内容或验收结果；正式来源锚点仍须实际读取。', count: homeOnlyReferences.size, level: 'warning' },
    { title: '操作细项尚未逐项核定进度', detail: '这里只列细项自己没有确定五档的记录，不从父模块推断。完成标准也不代表已经通过。', count: detailStats.unrated, level: 'warning' },
  ]
  let previous
  try { previous = JSON.parse(await readText(path.join(output, 'snapshot.json'))) } catch (error) { if (error.code !== 'ENOENT') throw error }
  const template = await readText(path.join(root, templatePath))
  const templateSha256 = digest(template)
  const version = (await readText(path.join(root, 'VERSION'))).trim()
  const data = { generatedAt: previous?.generatedAt || new Date().toISOString(), version, sources, templateSha256, modules, ...ledger, roadmap, details, detailDependencies, detailStats, homeOnlyReferences: [...homeOnlyReferences].sort(), checks }
  const serialized = () => JSON.stringify(data, null, 2) + '\n'
  if (!check && previous && JSON.stringify({ ...previous, generatedAt: '' }) !== JSON.stringify({ ...data, generatedAt: '' })) data.generatedAt = new Date().toISOString()
  const json = serialized()
  const marker = '/*__FEATURE_PROGRESS_DATA__*/'
  if (template.split(marker).length !== 2) throw new Error('模板必须有且只有一个数据标记。')
  // Prevent source text from terminating the script element. The UI also uses textContent.
  const safeJson = JSON.stringify(data).replace(/</g, '\\u003c').replace(/\u2028/g, '\\u2028').replace(/\u2029/g, '\\u2029')
  const html = template.replace(marker, safeJson)
  const markdown = roadmapMarkdown(data)
  const detailDocument = detailsMarkdown(data)
  if (check) {
    const actualHtml = await readText(path.join(output, 'index.html'))
    const actualMarkdown = await readText(path.join(output, '工程脑图.md'))
    const actualDetails = await readText(path.join(output, '功能细项.md'))
    if (!previous || json !== await readText(path.join(output, 'snapshot.json')) || html !== actualHtml || markdown !== actualMarkdown || detailDocument !== actualDetails) throw new Error('功能预览已过期，请运行 npm run features:build 后再检查。')
  } else {
    await mkdir(output, { recursive: true })
    await writeFile(path.join(output, 'snapshot.json'), json, 'utf8')
    await writeFile(path.join(output, 'index.html'), html, 'utf8')
    await writeFile(path.join(output, '工程脑图.md'), markdown, 'utf8')
    await writeFile(path.join(output, '功能细项.md'), detailDocument, 'utf8')
  }
  console.log(`${check ? '检查通过' : '已生成'}：${modules.length} 条模块/范围记录，${ledger.requirements.length} 条现行需求；${missing.length} 条历史模块待关联，${unrated.length} 条待核定五档。`)
  console.log(`操作细项 ${details.length} 条，覆盖 ${detailStats.coveredModules}/${detailStats.moduleCount} 条模块记录，${detailDependencies.length} 条细项关系；${detailStats.unrated} 条细项未逐项核定进度。`)
  console.log('结构与快照检查不代替对话漏记核对、业务验收或发布验收。')
}

main().catch(error => { console.error(`功能与进度：${error.message}`); process.exitCode = 1 })
