export type CanvasMediaStateTone = 'ready' | 'attention' | 'active' | 'quiet';

export type CanvasMediaState = {
  label: string;
  tone: CanvasMediaStateTone;
  title: string;
};

export function atelierCanvasMediaState(input: {
  refType: string;
  ref?: Record<string, any> | null;
  media?: Record<string, any> | null;
  objectsState?: 'loading' | 'ready' | 'error';
}): CanvasMediaState {
  const type = String(input.refType || '');
  const media = input.media || {};
  const ref = input.ref || {};
  const state = String(media.state || '');
  if (input.objectsState === 'loading') return {label: '读取中', tone: 'quiet', title: '正在读取关联内容'};
  if (input.objectsState === 'error') return {label: '待恢复', tone: 'attention', title: '关联内容读取失败，可重新打开画布'};
  if (state === 'unavailable') return {label: '引用失效', tone: 'attention', title: '素材引用不可用，请重新绑定'};
  if (state === 'missing') return {label: type === 'shot' ? '待生成' : '待补素材', tone: 'attention', title: type === 'shot' ? '镜头尚无可预览产出' : '尚未关联可复用素材'};
  if (state === 'ready') {
    const status = String(media.status || '');
    const statusLabel = String(media.status_label || '');
    if (status === 'selected' || status === 'adopted' || status === 'approved' || status === 'published' || /已选中|已采用|已批准/.test(statusLabel)) return {label: statusLabel === '已选中' ? '当前采用' : statusLabel || '当前采用', tone: 'active', title: '当前采用版本'};
    if (status === 'pending' || status === 'review' || /待审|待确认/.test(statusLabel)) return {label: statusLabel || '待复核', tone: 'attention', title: '等待人工复核'};
    return {label: statusLabel || '素材就绪', tone: 'ready', title: '已有可预览素材'};
  }
  if (type === 'shot') return {label: ref.prompt || ref.visual ? '可生成' : '需补描述', tone: ref.prompt || ref.visual ? 'quiet' : 'attention', title: ref.prompt || ref.visual ? '可以开始生成镜头' : '先补充镜头画面描述'};
  if (type === 'candidate') return {label: '待选择', tone: 'quiet', title: '候选尚未采用'};
  if (type === 'asset_anchor') return {label: '待补素材', tone: 'attention', title: '尚未关联可复用素材'};
  if (type === 'source_manifest') return {label: '来源已记录', tone: 'quiet', title: '来源记录可核对'};
  if (type === 'note') return {label: '', tone: 'quiet', title: '画布备注'};
  return {label: '未登记', tone: 'quiet', title: '状态未登记'};
}


