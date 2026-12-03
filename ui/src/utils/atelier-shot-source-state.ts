export type ShotSourceState = {
  label: string;
  tone: 'ready' | 'attention' | 'quiet' | 'active';
  title: string;
};

export function atelierShotSourceState(input: {
  takes?: unknown[];
  selectedSourceAssetID?: unknown;
  availableAssetIDs?: string[];
  sourceCut?: boolean;
}): ShotSourceState {
  const takes = Array.isArray(input.takes) ? input.takes : [];
  const selected = String(input.selectedSourceAssetID || '');
  const available = new Set(Array.isArray(input.availableAssetIDs) ? input.availableAssetIDs : []);
  if (selected && available.has(selected)) return {label: '已选素材', tone: 'active', title: '已为剪辑镜头选择现有素材'};
  if (selected && !available.has(selected)) return {label: '素材失效', tone: 'attention', title: '已选素材不在当前素材清单中，请重新选择'};
  if (takes.length) return {label: '已有版本', tone: 'ready', title: '镜头已有 Take 可审看'};
  if (input.sourceCut && available.size) return {label: '待选素材', tone: 'attention', title: '已有素材可用，请从素材区为镜头选择画面，无需先生成'};
  return {label: '待生成', tone: 'quiet', title: '镜头暂无 Take，可按镜头设置生成'};
}
