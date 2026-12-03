export type WorkflowApplicabilityInput = {
  workflow_id?: unknown;
  capabilities?: unknown;
  steps?: unknown;
};

const VIDEO_CAPABILITY_PREFIXES = [
  'media.workbench.creative.',
  'media.workbench.preview.',
  'media.workbench.quality.',
  'media.workbench.render.',
  'media.workbench.timeline.',
];

export function workflowVideoCapabilities(workflow: WorkflowApplicabilityInput): string[] {
  const declared = Array.isArray(workflow.capabilities) ? workflow.capabilities : [];
  const stepItems = Array.isArray(workflow.steps) ? workflow.steps : [];
  const stepCapabilities = stepItems.map((step) => step && typeof step === 'object' ? (step as Record<string, unknown>).capability_id : '');
  return [...new Set([...declared, ...stepCapabilities]
    .map((value) => value === null || value === undefined ? '' : String(value).trim())
    .filter((value) => VIDEO_CAPABILITY_PREFIXES.some((prefix) => value.startsWith(prefix))))];
}

export function workflowAppliesToVideoWorkbench(workflow: WorkflowApplicabilityInput): boolean {
  return workflowVideoCapabilities(workflow).length > 0;
}

export function workflowApplicabilityReason(workflow: WorkflowApplicabilityInput): string {
  const capabilities = workflowVideoCapabilities(workflow);
  if (capabilities.length) return `调用 ${capabilities.length} 项视频制作能力`;
  const workflowID = workflow.workflow_id === null || workflow.workflow_id === undefined ? '' : String(workflow.workflow_id);
  if (workflowID.startsWith('com.himind.media.workflow.')) return '媒体工作流，但未声明当前创作台可执行能力';
  return '与视频创作稿无关';
}
