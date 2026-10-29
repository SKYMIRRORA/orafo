/** What the next personal-agent turn can actually use.
 * Profile text is copied into the turn when memory is on.
 * Long-term memories are not. personal_memory_search only sees active
 * personal memories, plus active memories of the open project, and returns
 * at most eight substring matches in the order they were saved.
 */
export const PERSONAL_MEMORY_SEARCH_LIMIT = 8;

export type ArchiveMemory = {
  id: string;
  text: string;
  projectId?: string;
  status: 'active' | 'inactive' | 'deleted';
  supersedesId?: string;
  revision: number;
};

export function memoryReach(memory: Pick<ArchiveMemory, 'projectId' | 'status'>, projectId?: string): 'searchable' | 'held' {
  if (memory.status !== 'active') return 'held';
  if (!memory.projectId) return 'searchable';
  if (projectId && memory.projectId === projectId) return 'searchable';
  return 'held';
}

export function reachLabel(memory: Pick<ArchiveMemory, 'projectId' | 'status'>, projectId?: string) {
  const scope = !memory.projectId ? '个人通用' : projectId && memory.projectId === projectId ? '当前项目' : projectId ? '其他项目' : '未打开的项目';
  return `${scope} · ${memoryReach(memory, projectId) === 'searchable' ? '可检索' : '检索不到'}`;
}

export function correctionLineage(memories: ArchiveMemory[]) {
  const byId = new Map(memories.map(item => [item.id, item]));
  return memories.filter(item => item.status !== 'deleted' && item.supersedesId).map(item => ({
    current: item,
    previous: item.supersedesId ? byId.get(item.supersedesId) : undefined,
  }));
}

export type ArchiveMemoryFilter = { query?: string; status?: 'all' | 'active' | 'inactive' | 'deleted' };

/** Client-side list filter for the memory panel. The query matches the visible
 * body text case-insensitively; the status facet keeps the original grouping.
 * It never changes what the next turn can retrieve. */
export function filterArchiveMemories(memories: ArchiveMemory[], filter: ArchiveMemoryFilter = {}): ArchiveMemory[] {
  const query = (filter.query ?? '').trim().toLowerCase();
  const status = filter.status ?? 'all';
  return memories.filter(item => {
    if (status !== 'all' && item.status !== status) return false;
    if (query && !item.text.toLowerCase().includes(query)) return false;
    return true;
  });
}

export function archiveHeadline(state: 'loading' | 'error' | 'ready', searchable: number) {
  if (state === 'loading') return '正在读取已经记下的内容。';
  if (state === 'error') return '记下的内容还没有读出来。可以重试，不会把它当成没有偏好。';
  if (!searchable) return '使用记忆打开时，称呼和协作方式会放进下一轮。还没有可以检索的长期偏好。';
  return `使用记忆打开时，称呼和协作方式会放进下一轮。另有 ${searchable} 条偏好可以按你的原话检索。`;
}

export function archiveFacts(input: { searchable: number; held: number; projectOpen: boolean }) {
  const pool = input.projectOpen
    ? `正在使用的个人偏好，和当前项目里正在使用的偏好，一共 ${input.searchable} 条在检索范围内。`
    : `正在使用的个人偏好一共 ${input.searchable} 条在检索范围内。项目里的偏好要打开那个项目才进检索。`;
  return {
    profile: '使用记忆打开时，称呼和协作方式整段放进下一轮，只作参考，不能当成操作许可。你这一句的要求优先。',
    search: `长期偏好不整份放进去。${pool}按正文是否包含来对，对得上的按记下的先后，一次最多 ${PERSONAL_MEMORY_SEARCH_LIMIT} 条。`,
    held: input.held
      ? `另外 ${input.held} 条已停用，或属于现在没打开的项目，检索不到。`
      : '已停用的偏好，以及没打开的项目里的偏好，检索不到。现在没有这样的记录。',
    optOut: '对话里关掉「使用个人记忆」后，这一轮不放资料，也不能检索。已经发出的一轮仍按当时记下的版本核对。',
    history: '最近十二轮已经完成的对话里，用过后来停用或遗忘的偏好的回答，不会再带上。',
    image: '要出图时，先给你看项目、卡片、提示词和画幅。确认后才生成一张，结果是未采用的候选。模型说完成，不算这张图已经做好。',
    write: '对话里说记住、更正或遗忘，会先审阅正文和范围。遗忘和替代要再确认一次。这一页上的按钮会直接写入。',
    chain: '编辑只改这一条自己的正文。更正并替代会停用旧记录并新建一条，同一条更正链里只能有一条在用。遗忘会清掉正文，不能再启用。',
  };
}

export function turnMemoryNote(enabled: boolean) {
  return enabled
    ? `这一轮会放进称呼和协作方式。长期偏好按正文是否包含来检索，对得上的按记下的先后，一次最多 ${PERSONAL_MEMORY_SEARCH_LIMIT} 条。`
    : '这一轮不放称呼和协作方式，也不检索长期偏好。';
}
