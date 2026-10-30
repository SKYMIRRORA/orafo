import type { Project } from "@/lib/studio";

export const FIRST_CANVAS = "canvas-1";

export function canvasBoards(project: Project) {
  const saved = project.script.scriptStudio?.boards ?? [];
  return saved.length ? saved.slice(0, 12) : [{ id: FIRST_CANVAS, name: "画布 1" }];
}

export function activeCanvasId(project: Project) {
  const boards = canvasBoards(project);
  const id = project.script.scriptStudio?.board;
  return boards.some(board => board.id === id) ? id! : boards[0].id;
}

/** Nodes without an assignment stay on the first canvas. */
export function nodeOnCanvas(project: Project, nodeId: string) {
  const boards = canvasBoards(project);
  const active = activeCanvasId(project);
  const placed = project.script.scriptStudio?.boardNodes?.[nodeId];
  if (placed) return placed === active;
  return active === boards[0].id;
}


/** Board id a node lives on; unassigned nodes stay on the first canvas. */
export function nodeCanvasId(project: Project, nodeId: string) {
  const boards = canvasBoards(project);
  const placed = project.script.scriptStudio?.boardNodes?.[nodeId];
  if (placed && boards.some(board => board.id === placed)) return placed;
  return boards[0].id;
}


function studioOf(project: Project) {
  return project.script.scriptStudio ?? { mode: "general" as const, section: "outline", issues: [] as string[] };
}

export function assignNodeCanvas(project: Project, nodeId: string): Project {
  const boards = canvasBoards(project);
  if (boards.length < 2) return project;
  const active = activeCanvasId(project);
  const studio = studioOf(project);
  return {
    ...project,
    script: {
      ...project.script,
      scriptStudio: { ...studio, boards, board: active, boardNodes: { ...studio.boardNodes, [nodeId]: active } },
    },
  };
}

export function addCanvas(project: Project): Project | null {
  const boards = canvasBoards(project);
  if (boards.length >= 12) return null;
  const id = globalThis.crypto.randomUUID();
  const next = [...boards, { id, name: `画布 ${boards.length + 1}` }];
  const studio = studioOf(project);
  return {
    ...project,
    updatedAt: Date.now(),
    script: { ...project.script, scriptStudio: { ...studio, boards: next, board: id, ...(studio.boardNodes ? { boardNodes: studio.boardNodes } : {}) } },
  };
}

export function selectCanvas(project: Project, id: string): Project {
  const boards = canvasBoards(project);
  if (!boards.some(board => board.id === id) || id === activeCanvasId(project)) return project;
  const studio = studioOf(project);
  return {
    ...project,
    updatedAt: Date.now(),
    script: { ...project.script, scriptStudio: { ...studio, boards, board: id, ...(studio.boardNodes ? { boardNodes: studio.boardNodes } : {}) } },
  };
}

export function renameCanvas(project: Project, id: string, name: string): Project | null {
  const nextName = name.trim().slice(0, 40);
  if (!nextName) return null;
  const boards = canvasBoards(project);
  if (!boards.some(board => board.id === id)) return null;
  if (boards.find(board => board.id === id)?.name === nextName) return project;
  const next = boards.map(board => board.id === id ? { ...board, name: nextName } : board);
  const studio = studioOf(project);
  return {
    ...project,
    updatedAt: Date.now(),
    script: { ...project.script, scriptStudio: { ...studio, boards: next, board: activeCanvasId(project), ...(studio.boardNodes ? { boardNodes: studio.boardNodes } : {}) } },
  };
}

export function deleteCanvas(project: Project, id: string): Project | null {
  const boards = canvasBoards(project);
  if (boards.length <= 1 || !boards.some(board => board.id === id)) return null;
  const next = boards.filter(board => board.id !== id);
  const fallback = next[0].id;
  const current = activeCanvasId(project);
  const active = current === id || !next.some(board => board.id === current) ? fallback : current;
  const studio = studioOf(project);
  const boardNodes = { ...(studio.boardNodes ?? {}) };
  for (const [nodeId, boardId] of Object.entries(boardNodes)) {
    if (boardId === id) boardNodes[nodeId] = fallback;
  }
  return {
    ...project,
    updatedAt: Date.now(),
    script: {
      ...project.script,
      scriptStudio: {
        ...studio,
        boards: next,
        board: active,
        ...(Object.keys(boardNodes).length ? { boardNodes } : {}),
      },
    },
  };
}
