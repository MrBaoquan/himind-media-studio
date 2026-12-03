export type TakeSummary = {
  id: string;
  index: number;
  status: string;
  statusLabel: string;
  qaLabel: string;
  isSelected: boolean;
  path: string;
  title: string;
};

export function summarizeShotTakes(shot: Record<string, any> | null | undefined): TakeSummary[] {
  if (!shot || typeof shot !== 'object') return [];
  const takes = Array.isArray(shot.takes) ? shot.takes : [];
  const selectedID = String(shot.selected_take_id || '');
  return takes.map((take, index) => {
    const id = String(take?.id || `take-${index + 1}`);
    const isSelected = Boolean(selectedID && id === selectedID) || String(take?.status || '') === 'selected';
    const status = String(take?.status || 'candidate');
    const qaStatus = String(take?.qa_status || '');
    const statusLabel = isSelected ? '已采用' : status === 'rejected' ? '不采用' : status === 'candidate' ? '候选' : status || '候选';
    const qaLabel = qaStatus === 'passed' ? '检查通过' : qaStatus === 'failed' ? '检查失败' : qaStatus ? '检查待核验' : '尚未检查';
    const kind = String(take?.kind || '');
    return {
      id,
      index: index + 1,
      status,
      statusLabel,
      qaLabel,
      isSelected,
      path: String(take?.path || ''),
      title: `版本 ${index + 1} · ${statusLabel}${kind ? ` · ${kind}` : ''}`,
    };
  });
}
