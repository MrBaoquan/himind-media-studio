export type ContinuityRetakeState = {
  tone: 'ok' | 'warn' | 'error' | 'muted';
  label: string;
  detail: string;
};

export function continuityRetakeState(task: Record<string, any> | null | undefined, reviewStatus: string): ContinuityRetakeState | null {
  if (!task || Object.keys(task).length === 0) return null;
  const state = String(task.state || '').trim();
  const reason = String(task.reason || '').trim();
  if (state === 'resolved') {
    const take = String(task.resolved_take_id || '').trim();
    return {
      tone: reviewStatus === 'pending' || reviewStatus === 'stale' ? 'warn' : 'ok',
      label: '新 Take 已采用',
      detail: `${take ? `${take} 已替换旧画面；` : ''}需重新播放并完成连续性审片后才能交付。`,
    };
  }
  if (state === 'cancelled') return {tone: 'muted', label: '重拍请求已取消', detail: reason || '该镜头不再要求重拍。'};
  return {tone: 'warn', label: '等待重拍结果', detail: reason || '请生成并采用一条不同于旧版本的已归档视频 Take。'};
}
