import { existsSync, mkdirSync, writeFileSync } from 'node:fs';
import { createProject } from '../../web/lib/studio.ts';
import { buildAiContext } from '../../web/lib/ai-contract.ts';
import { createAiHandler } from '../../web/lib/server/astra.ts';

const cases = [
 ['story', '海边老人收到未来的信。输出九个连续镜头。', 9],
 ['story', '一只小猫在车站寻找主人。输出六个镜头，温暖结尾。', 6],
 ['story', '咖啡品牌广告，从烘焙豆到清晨第一杯。输出六镜，不能编造功效。', 6],
 ['story', '竖屏水墨短片，渔夫在雨中归家。三个镜头。', 3],
 ['story', '三个镜头讲清一个孩子修好玩具的过程，无对白。', 3],
 ['story', '夜晚的旧书店，一本书每晚更换结局。九镜悬疑故事。', 9],
 ['story', '荒漠宇航员寻找失踪的机器人。六镜，保留人物服装连续性。', 6],
 ['story', '香水广告，一颗露珠到花瓣再到瓶身，六镜。', 6],
 ['story', '森林中的邮递员把最后一封信送给古树，九镜。', 9],
 ['story', '城市停电后，邻居们点亮楼道。六镜，空间方向清晰。', 6],
 ['node', '把当前镜头改为雨夜，保留角色和地点。'],
 ['node', '保持故事，用一个低机位近景突出信封。'],
 ['node', '只修改当前节点，画面不要新增人物。'],
 ['node', '让当前动作更清楚、更容易拍摄，保持简短。'],
 ['node', '把光线改为清晨侧逆光。'],
 ['node', '保留人物外观，补充衣服的可辨认细节。'],
 ['node', '当前画面改为固定镜头，避免动作互相矛盾。'],
 ['node', '将本节点提示词压缩到约一百字。'],
 ['node', '让场景空间更连贯，人物不突然跨越画面。'],
 ['node', '输出中文，并在回复中只说明实际完成的修改。'],
];

if (!process.argv.includes('--live')) {
 console.log(JSON.stringify({ live: false, count: cases.length, cases: cases.map(([action, instruction, shots], i) => ({ id: i + 1, action, instruction, expectedShots: shots })) }, null, 2));
 process.exit(0);
}
const envFile = new URL('../.env', import.meta.url);
if (existsSync(envFile)) process.loadEnvFile(envFile);
if (!process.env.OPENAI_API_KEY) throw new Error('尚未配置服务端密钥，未发起任何模型调用');
const handle = createAiHandler({ apiKey: () => process.env.OPENAI_API_KEY, authorize: () => 'eval-owner' });
const results = [];
for (const [index, [action, instruction, expectedShots]] of cases.entries()) {
 if (index) await new Promise(resolve => setTimeout(resolve, 6100));
 const project = createProject({ title: `评测 ${index + 1}`, prompt: instruction, kind: 'agent', style: '电影写实', ratio: instruction.includes('竖屏') ? '9:16' : '16:9' });
 const nodeId = action === 'story' ? project.script.id : project.shots[0].id;
 const input = { requestId: crypto.randomUUID(), projectId: project.id, nodeId, instruction, context: buildAiContext(project, nodeId, action) };
 const started = performance.now();
 const response = await handle(new Request(`http://localhost/api/ai/${action}`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(input) }), action);
 const body = await response.json();
 const record = { id: index + 1, action, instruction, status: response.status, latencyMs: Math.round(performance.now() - started), expectedShots, actualShots: body.result?.shots?.length, structurePassed: response.ok && (!expectedShots || body.result?.shots?.length === expectedShots), response: body, humanScores: { consistency: null, filmability: null, instructionFollowing: null } };
 results.push(record);
 console.log(JSON.stringify({ id: record.id, status: record.status, latencyMs: record.latencyMs, structurePassed: record.structurePassed, usage: body.usage }));
}
const output = new URL('../data/astra-evals/', import.meta.url);
mkdirSync(output, { recursive: true });
const file = new URL(`${new Date().toISOString().replaceAll(':', '-')}.json`, output);
writeFileSync(file, JSON.stringify({ model: 'gpt-6-astra', results }, null, 2));
console.log(`评测报告已保存到 ${file.pathname}`);
