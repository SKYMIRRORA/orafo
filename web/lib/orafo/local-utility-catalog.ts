import type { DirectoryTool } from './tool-directory';

export type LocalUtilityField = {
  name: string;
  label: string;
  type: 'text' | 'number' | 'select';
  defaultValue: string;
  placeholder?: string;
  min?: number;
  max?: number;
  options?: readonly { value: string; label: string }[];
};

export type LocalUtilityTool = DirectoryTool & {
  mode: 'utility';
  inputLabel: string;
  inputPlaceholder: string;
  fields: readonly LocalUtilityField[];
  exampleInput: string;
  exampleOptions: Readonly<Record<string, string>>;
};
export type LocalUtility = LocalUtilityTool;

const localBoundary = '在当前浏览器本机处理；不创建工程、不调用模型，也不上传输入内容。';
const resultSteps = ['填写或粘贴输入', '核对参数并执行', '查看实际结果', '复制或下载结果'];

export const LOCAL_UTILITY_TOOLS: readonly LocalUtilityTool[] = [
  {
    id: 'utility-text-chunk', name: '文本分块', englishName: 'Text Chunking', group: 'utilities', mode: 'utility', tags: ['文本处理', '长文整理'],
    summary: '按 Unicode 字符切分长文，保留原始文字并设置相邻分块的重叠。', result: '含字符范围与原文的分块 JSON',
    steps: resultSteps, boundaries: [localBoundary, '按 Unicode 码点计数，不是模型 token；不自动概括或删改文字。', '输入最多 200000 个 UTF-16 单元，最多输出 200 块。'],
    entryHint: '粘贴原文，直接在本机分块。', inputLabel: '待分块文本', inputPlaceholder: '粘贴需要分块的原始文字。',
    fields: [{ name: 'size', label: '每块字符数', type: 'number', defaultValue: '1000', min: 1, max: 20000 }, { name: 'overlap', label: '重叠字符数', type: 'number', defaultValue: '100', min: 0, max: 19999 }],
    exampleInput: '雨停了，街口的灯还亮着。快递员捧着一封没有地址的信，沿着石阶往上走。门里传来一声熟悉的咳嗽。', exampleOptions: { size: '20', overlap: '4' },
  },
  {
    id: 'utility-json-extract', name: 'JSON 字段提取', englishName: 'JSON Field Extraction', group: 'utilities', mode: 'utility', tags: ['数据处理', '字段提取'],
    summary: '从 JSON 对象或数组中按明确字段路径提取真实值。', result: '保持 JSON 数据类型的提取结果',
    steps: resultSteps, boundaries: [localBoundary, "支持根 $、$.字段、[索引] 和 ['键']；不支持通配符、过滤器、递归搜索或脚本。", '只访问自有字段；禁止原型路径。超出安全整数或深度范围时明确拒绝。'],
    entryHint: '输入 JSON 和字段路径后在本机提取。', inputLabel: 'JSON 数据', inputPlaceholder: '{"作品":{"镜头":[{"标题":"雨夜来信"}]}}',
    fields: [{ name: 'path', label: '字段路径', type: 'text', defaultValue: '$', placeholder: '$.作品.镜头[0].标题' }],
    exampleInput: '{"作品":{"镜头":[{"标题":"雨夜来信","时长":8},{"标题":"灯下等候","时长":6}]}}', exampleOptions: { path: '$.作品.镜头[0].标题' },
  },
  {
    id: 'utility-regex-extract', name: '正则提取', englishName: 'Regular Expression Extraction', group: 'utilities', mode: 'utility', tags: ['文本处理', '内容提取'],
    summary: '在独立工作线程里提取匹配文字、捕获组和位置。', result: '最多 500 个匹配的 JSON，含捕获组与 UTF-16 位置',
    steps: resultSteps, boundaries: [localBoundary, '表达式只在可终止的工作线程执行，支持 g、i、m、u 标志；不执行替换脚本。', '位置是 JavaScript UTF-16 索引；到达 500 个匹配时停止，不代表已扫描完整输入。'],
    entryHint: '粘贴文本和正则表达式，在线程中提取。', inputLabel: '待匹配文本', inputPlaceholder: '例如：镜头 01：雨夜来信\n镜头 02：灯下等候',
    fields: [{ name: 'pattern', label: '正则表达式', type: 'text', defaultValue: '镜头\\s*(\\d+)', placeholder: '无需两侧的 / 分隔符' }, { name: 'flags', label: '匹配标志', type: 'text', defaultValue: 'gmu', placeholder: '仅支持 gimu，不可重复' }],
    exampleInput: '镜头 01：雨夜来信\n镜头 02：灯下等候', exampleOptions: { pattern: '镜头\\s*(\\d+)', flags: 'gmu' },
  },
  {
    id: 'utility-math', name: '数学表达式', englishName: 'Math Expression', group: 'utilities', mode: 'utility', tags: ['数据处理', '数值计算'],
    summary: '用受限表达式计算时长、比例和数量，不执行 JavaScript。', result: '有限数值的纯文本计算结果',
    steps: resultSteps, boundaries: [localBoundary, '支持 + - * / % ^、括号、pi/e 和 sqrt/abs/floor/ceil/round/pow；不支持变量、赋值或代码。', '使用 JavaScript 浮点数；非有限结果与除零会报错，不用于要求十进制精确的小数账务。'],
    entryHint: '输入算式，在本机计算结果。', inputLabel: '数学表达式', inputPlaceholder: '(8 + 6 + 10) / 3', fields: [],
    exampleInput: 'round((8 + 6 + 10) / 3)', exampleOptions: {},
  },
  {
    id: 'utility-chart', name: '数据柱状图', englishName: 'Data Bar Chart', group: 'utilities', mode: 'utility', tags: ['数据处理', '图表'],
    summary: '把带标签的有限数值转换为可预览、下载的本机 SVG 柱状图。', result: '完整独立 SVG 柱状图文件',
    steps: resultSteps, boundaries: [localBoundary, '输入为 {title,labels,values} JSON，最多 50 项；支持零值和负值。', '这是本机柱状图，不执行 ECharts 配置或外部脚本；标签会转义。'],
    entryHint: '输入标签与数值，直接生成 SVG。', inputLabel: '图表数据 JSON', inputPlaceholder: '{"title":"镜头时长","labels":["开场","转折","结尾"],"values":[8,6,10]}', fields: [],
    exampleInput: '{"title":"镜头时长（秒）","labels":["开场","转折","结尾"],"values":[8,6,10]}', exampleOptions: {},
  },
  {
    id: 'utility-qrcode', name: '二维码', englishName: 'QR Code', group: 'utilities', mode: 'utility', tags: ['二维码', '图像导出'],
    summary: '把明确文本或链接在本机编码成可下载的二维码。', result: '供扫描核对的二维码图片',
    steps: resultSteps, boundaries: [localBoundary, '只编码输入文本，不打开链接、缩短网址或验证目标页面。', '内容容量取决于文本与纠错等级；生成后仍需实际扫码核对。'],
    entryHint: '填写文本或链接，在本机生成二维码。', inputLabel: '二维码内容', inputPlaceholder: '填写希望编码的文字或完整链接。',
    fields: [{ name: 'level', label: '纠错等级', type: 'select', defaultValue: 'M', options: [{ value: 'L', label: 'L · 低' }, { value: 'M', label: 'M · 中' }, { value: 'Q', label: 'Q · 较高' }, { value: 'H', label: 'H · 高' }] }, { name: 'margin', label: '留白模块数', type: 'number', defaultValue: '4', min: 4, max: 12 }],
    exampleInput: 'https://example.com/creative-work', exampleOptions: { level: 'M', margin: '4' },
  },
];
export const LOCAL_UTILITIES = LOCAL_UTILITY_TOOLS;

export function getLocalUtility(id: string): LocalUtilityTool | undefined {
  return LOCAL_UTILITY_TOOLS.find(tool => tool.id === id);
}
