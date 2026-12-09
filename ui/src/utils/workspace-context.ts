const stages = ['brief', 'plan', 'board', 'cut', 'review', 'deliver'];
export type EditingStage = 'brief' | 'plan' | 'board' | 'cut';
export function isEditingStage(stage: unknown): stage is EditingStage {
  return stage === 'brief' || stage === 'plan' || stage === 'board' || stage === 'cut';
}
export function workspaceContextKey(workspace: string) { return `himind.workbench.context:${workspace.replace(/\\/g, '/').toLowerCase()}`; }
export function readWorkspaceContext(workspace: string): {projectId?: string; stage?: string; editStage?: EditingStage; creativeId?: string; creativeOpen?: boolean} {
  try {
    const item = JSON.parse(localStorage.getItem(workspaceContextKey(workspace)) || '{}');
    return {projectId: typeof item.projectId === 'string' ? item.projectId : undefined, stage: stages.includes(item.stage) ? item.stage : 'brief',
      editStage: isEditingStage(item.editStage) ? item.editStage : isEditingStage(item.stage) ? item.stage : undefined,
      creativeId: typeof item.creativeId === 'string' ? item.creativeId : undefined, creativeOpen: item.creativeOpen === true};
  } catch { return {}; }
}
