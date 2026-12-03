export type StyleManualReviewAction = 'pending' | 'approved' | 'returned';
export type StyleManualReviewState = 'missing' | 'current' | 'stale' | 'invalid';
export type StyleManualReview = {
  state?: StyleManualReviewState | string;
  state_label?: string;
  action?: StyleManualReviewAction | string;
  action_label?: string;
  reviewer?: string;
  reviewed_at?: string;
  note?: string;
  watched_full_sample?: boolean;
  originality_risk_confirmed?: boolean;
  rights_boundary_confirmed?: boolean;
  audit_sha256?: string;
  target_video_sha256?: string;
};
export type StyleManualReviewProjection = {
  tone: 'ok' | 'warn' | 'error' | 'muted';
  label: string;
  detail: string;
  canApprove: boolean;
};
export type StyleManualReviewDraft = {
  action: StyleManualReviewAction;
  reviewer: string;
  note: string;
  watchedFullSample: boolean;
  originalityRiskConfirmed: boolean;
  rightsBoundaryConfirmed: boolean;
};
export function emptyStyleManualReviewDraft(): StyleManualReviewDraft {
  return {action: 'pending', reviewer: '', note: '', watchedFullSample: false, originalityRiskConfirmed: false, rightsBoundaryConfirmed: false};
}
export function styleManualReviewProjection(
  automaticDecision: string,
  review: StyleManualReview | null | undefined,
): StyleManualReviewProjection {
  const state = String(review?.state ?? 'missing');
  const action = String(review?.action ?? 'pending');
  if (state === 'stale') return {tone: 'error', label: '审片结果已失效', detail: String(review?.state_label || '审计报告或样片已变化，请重新播放并审片。'), canApprove: false};
  if (state === 'invalid') return {tone: 'error', label: '审片记录不完整', detail: String(review?.state_label || '请重新填写结论与依据。'), canApprove: false};
  if (action === 'returned') return {tone: 'warn', label: '人工退回修改', detail: String(review?.note || '审片人已退回，请补充修改依据。'), canApprove: true};
  if (action === 'approved' && state === 'current') return {tone: 'ok', label: '人工已通过', detail: '样片播放、原创风险和授权边界已由审片人确认。', canApprove: false};
  if (action === 'pending' && state === 'current') return {tone: 'warn', label: '人工待复核', detail: '已保存待复核记录，尚未形成发布结论。', canApprove: true};
  return {
    tone: automaticDecision === 'approved' ? 'warn' : 'muted',
    label: '等待人工审片',
    detail: automaticDecision === 'approved'
      ? '自动检查已通过，但仍需人工看片并确认原创与授权边界。'
      : '自动检查不能替代人工结论。',
    canApprove: true,
  };
}
