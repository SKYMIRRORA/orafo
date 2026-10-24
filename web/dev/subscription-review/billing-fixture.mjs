// Synthetic, read-only data for the local design review. No real account or payment state.
const gib = value => value * 1024 ** 3;
const capacity = (tier, name, generationConcurrent, generationPer10Min, storageBytes, members, editors, tokens, tokenWrite, inspectConcurrent) => ({
  tier, name, generationConcurrent, generationPer10Min,
  dictationConcurrent: tier === 'unsubscribed' ? 1 : 2,
  dictationPer10Min: tier === 'unsubscribed' ? 10 : 30,
  transcriptionConcurrent: tier === 'unsubscribed' ? 1 : 2,
  transcriptionPer10Min: tier === 'unsubscribed' ? 10 : 20,
  storageBytes, storageBytesEffective: storageBytes, members, editors, tokens, tokenWrite, inspectConcurrent,
});

export const plans = [
  ['chenghuai', '澄怀', 100000, 11000, 126000],
  ['yishi', '遗世', 200000, 22000, 252000],
  ['yufeng', '御风', 600000, 66000, 756000],
  ['lingxu', '凌虚', 1200000, 132000, 1512000],
  ['yuhua', '羽化', 2400000, 264000, 3024000],
].map(([id, name, credits, monthFen, yearFen]) => ({ id, name, credits, monthFen, yearFen }));

const capacities = [
  capacity('chenghuai', '澄怀', 2, 20, gib(20), 1, 0, 1, false, 1),
  capacity('yishi', '遗世', 2, 30, gib(20), 2, 0, 2, false, 1),
  capacity('yufeng', '御风', 4, 40, gib(50), 3, 1, 4, true, 1),
  capacity('lingxu', '凌虚', 4, 60, gib(80), 6, 2, 8, true, 2),
  capacity('yuhua', '羽化', 6, 60, gib(100), 9, 3, 12, true, 2),
];
const unsubscribedCapacity = capacity('unsubscribed', '未订阅', 1, 10, gib(5), 1, 0, 0, false, 0);

export const billing = {
  plans, paymentReady: false, balance: 0, subscriptionCredits: 0, topupCredits: 0,
  subscription: null, orders: [], capacities, unsubscribedCapacity,
  capacity: { ...unsubscribedCapacity, memberCount: 1, editorCount: 0, pendingInvites: 0, tokenCount: 0, storageUsedBytes: 0, storageReservedBytes: 0, inspectInFlight: 0, generationInFlight: 0 },
};

export const session = {
  role: 'owner', developer: false,
  user: { id: '71111111-1111-4111-8111-111111111111', name: '订阅设计预览', role: 'owner' },
  workspace: { id: '72222222-2222-4222-8222-222222222222', name: '设计预览工作室', role: 'owner' },
  csrfToken: 'synthetic-design-review-only',
};

export const readResponses = new Map([
  ['/api/v1/auth/session', session],
  ['/api/v1/auth/status', { needsSetup: false }],
  ['/api/v1/billing', billing],
  ['/api/v1/projects/page', { projects: [], hasMore: false }],
  ['/api/v1/runtime/capabilities', { capabilities: [] }],
  ['/api/v1/runtime/usage', { caps: { images: null }, used: { images: 0, videoSeconds: 0, speechSeconds: 0, textTokens: 0 }, project: null }],
  ['/api/v1/messages/unread', { count: 0 }],
  ['/api/v1/messages', { items: [], unread: 0, truncated: false }],
  ['/api/v1/workspace/audit', { items: [] }],
]);
