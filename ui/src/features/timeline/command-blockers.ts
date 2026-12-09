const messages: Record<string, string> = {
  TRACK_LOCKED: '轨道已锁定，请先解锁再编辑。',
  FONT_FAMILY_INVALID: '字体名称无效，请从字体列表重新选择。',
  CAPTION_TRACK_REQUIRED: '请选择一条台词字幕。',
  CAPTION_TEXT_SPLIT_INVALID: '文字断点已失效，请重新打开字幕拆分。',
  CAPTION_TIME_OUTSIDE_SEQUENCE: '字幕超出序列范围，请先调整时间。',
  CAPTION_ADJACENT_REQUIRED: '请选择同轨相邻的两条字幕。',
  CAPTION_MERGE_OVERLAP: '合并范围有重叠字幕，请先调整时间。',
  CAPTION_GAP_CONFIRM_REQUIRED: '合并会填满字幕间的空白，请先确认。',
  CAPTION_JOINER_INVALID: '请选择有效的文字连接方式。',
  CAPTION_MERGE_METADATA_MISMATCH: '字幕样式、来源或效果不同，请先统一后再合并。',
  SUBTITLE_TEXT_REQUIRED: '字幕不能为空。删除字幕请使用“删除片段”。',
  CLIP_RIPPLE_OVERLAP: '所在轨道有重叠片段，请先处理重叠，或使用删除（留空）。',
  RIPPLE_FOLLOW_LOCKED: '字幕或音效跟随范围内有锁定。请解锁，或关闭字幕和音效跟随。',
  RIPPLE_FOLLOW_PRIMARY_REQUIRED: '请只选择主视频轨片段，再使用字幕和音效跟随。',
  CLIP_LOCKED: '操作会影响已锁定片段，请先解锁。',
  CLIP_SOURCE_RANGE_INVALID: '素材可用范围不足，请调整片段时长或速度后重试。',
  CLIP_SOURCE_CUT_UNREPRESENTABLE: '此处不足一个源帧，无法分割。请移动播放头后重试。',
  CLIP_ID_DUPLICATE: '此处已有同名分段，请撤销上次操作或移动播放头后重试。',
  CUT_TRANSITION_INVALID: '转场设置无效，请重新选择效果和对齐方式。',
  CUT_TRANSITION_HANDLES: '切点两侧的素材余量不足，请缩短转场或调整对齐方式。',
  COLOR_KEYFRAME_ORDER_OR_RANGE_INVALID: '颜色关键帧超出片段范围或顺序异常，请先调整关键帧。',
};

export function timelineCommandBlockers(blockers: unknown): string {
  if (!Array.isArray(blockers)) return '';
  return blockers.map((blocker) => {
    const value = String(blocker);
    return messages[value.split(':', 1)[0]] ?? value;
  }).join('；');
}
