export type AtelierProposalIntentCopy = {
  title: string;
  impactLabel: string;
  impactValue: string;
  impactDetail: string;
  impactEmpty: string;
  inlineSummary: string;
  confirmLabel: string;
  confirmTitle: string;
  isResource: boolean;
};

export type AtelierProposalIntentInput = {
  schema?: unknown;
  intent?: unknown;
  risk_flags?: unknown;
  asset_id?: unknown;
  asset_version?: unknown;
  resource_id?: unknown;
  shot_id?: unknown;
};

const SHOT_RESOURCE_SCHEMA = 'himind.video.agent-shot-resource-proposal.v1';
const SHOT_RESOURCE_INTENT = 'link_reusable_asset';

export function atelierProposalIntentCopy(input: AtelierProposalIntentInput): AtelierProposalIntentCopy {
  const schema = String(input?.schema || '').trim().toLowerCase();
  const intent = String(input?.intent || '').trim().toLowerCase();
  if (schema === SHOT_RESOURCE_SCHEMA || intent === SHOT_RESOURCE_INTENT) {
    const assetId = String(input?.asset_id || '').trim();
    const assetVersion = String(input?.asset_version || '').trim();
    const resourceId = String(input?.resource_id || '').trim();
    const shotId = String(input?.shot_id || '').trim();
    const resourceName = [assetId && assetVersion ? `${assetId}@${assetVersion}` : assetId, resourceId]
      .filter(Boolean)
      .join(':') || '可复用资源';
    const shotName = shotId ? `镜头 ${shotId}` : '目标镜头';
    return {
      title: '可复用资源建议',
      impactLabel: '影响范围',
      impactValue: '镜头候选 Take',
      impactDetail: '加入资源候选；已存在时不重复添加，当前选中项保持不变。',
      impactEmpty: `将 ${resourceName} 加入${shotName}的候选 Take；已存在时不重复添加，当前选中项保持不变。应用前会重新核验资源包、使用记录与文件摘要。`,
      inlineSummary: '资源会加入镜头候选，不会改变当前选中项',
      confirmLabel: '确认接入',
      confirmTitle: '确认加入镜头候选',
      isResource: true,
    };
  }
  return {
    title: '画布调整建议',
    impactLabel: '画布影响',
    impactValue: '',
    impactDetail: '',
    impactEmpty: '当前版本没有可读的变更摘要，请拒绝并重新生成提案。',
    inlineSummary: '画布布局提案需先补充变更摘要',
    confirmLabel: '确认调整',
    confirmTitle: '确认并应用画布布局调整',
    isResource: false,
  };
}
