const stages = ['brief', 'plan', 'board', 'cut', 'review', 'deliver'];
export function workspaceContextKey(workspace: string) { return `himind.workbench.context:${workspace.replace(/\\/g, '/').toLowerCase()}`; }
export function readWorkspaceContext(workspace: string): {projectId?: string; stage?: string; creativeId?: string; creativeOpen?: boolean} {
  try {
    const item = JSON.parse(localStorage.getItem(workspaceContextKey(workspace)) || '{}');
    return {projectId: typeof item.projectId === 'string' ? item.projectId : undefined, stage: stages.includes(item.stage) ? item.stage : 'brief', creativeId: typeof item.creativeId === 'string' ? item.creativeId : undefined, creativeOpen: item.creativeOpen === true};
  } catch { return {}; }
}
