export type McpToolResult = {
  content?: Array<{type?: string; text?: string}>;
  isError?: boolean;
};

export type DavinciProbe = {
  available: boolean;
  running: boolean;
  version: string;
  error: string;
};

export function parseMcpTextPayload<T>(result: unknown): T | null {
  const blocks = Array.isArray((result as McpToolResult | null)?.content) ? (result as McpToolResult).content ?? [] : [];
  const text = blocks.map((block) => block?.type === 'text' ? String(block.text ?? '') : '').join('\n').trim();
  if (!text) return null;
  try {
    return JSON.parse(text) as T;
  } catch {
    return null;
  }
}

export function davinciProbeFromMcp(result: unknown): DavinciProbe {
  const parsed = parseMcpTextPayload<{running?: boolean; version?: string; error?: string}>(result);
  const error = String(parsed?.error ?? '').trim();
  const running = parsed?.running === true;
  return {
    available: !error,
    running,
    version: String(parsed?.version ?? '').trim(),
    error: error || (running ? '' : 'DaVinci Resolve 未运行或当前不可访问。'),
  };
}

export type NleHandoffResult = {
  state: 'ready' | 'blocked';
  ok: boolean;
  schema: string;
  session_id: string;
  manifest_path: string;
  manifest_sha256: string;
  manifest_path_absolute: string;
  session_dir_absolute: string;
  edl_path_absolute: string;
  fcpxml_path_absolute: string;
  renders_dir_absolute: string;
  roundtrip_dir_absolute: string;
  media_absolute_paths: string[];
  project_name: string;
  timeline_revision: number;
  timeline_sha256: string;
  canvas: {width: number; height: number};
  timebase: {num: number; den: number};
  duration_frames: number;
  clip_count: number;
  media_count: number;
  files: Array<{format: string; path: string; sha256: string; bytes: number}>;
  blockers: string[];
  warnings: string[];
};
export function davinciRenderSpecification(handoff: Pick<NleHandoffResult, 'canvas' | 'timebase'>) {
  const width = handoff.canvas?.width;
  const height = handoff.canvas?.height;
  const num = handoff.timebase?.num;
  const den = handoff.timebase?.den;
  if (![width, height, num, den].every((value) => Number.isSafeInteger(value) && value > 0)) return null;
  const frameRate = num / den;
  return {width, height, frameRate, frameRateLabel: `${Number(frameRate.toFixed(3))}fps${den === 1 ? '' : ` (${num}/${den})`}`};
}

export function davinciActionAvailability(input: {
  busy: boolean;
  dirty: boolean;
  online: boolean;
  revision: number;
  handoff: Pick<NleHandoffResult, 'state' | 'timeline_revision'> | null;
  sent: boolean;
  artifact: boolean;
  library: boolean;
  invalid?: boolean;
}) {
  const stale = !!input.handoff && input.handoff.timeline_revision !== input.revision;
  const current = !input.busy && !input.dirty && !stale && input.handoff?.state === 'ready';
  const connected = current && !input.invalid && input.online;
  return {
    stale,
    prepare: !input.busy && !input.dirty,
    validate: current,
    send: connected && !input.sent,
    render: connected && input.sent,
    qa: connected && input.sent,
    roundtrip: connected && input.sent,
    adopt: !input.busy && input.artifact && input.library,
  };
}

export function nleExchangeMessage(value: string): string {
  const text = String(value ?? '').trim();
  if (!text) return '';
  const separator = text.indexOf(':');
  const code = (separator >= 0 ? text.slice(0, separator) : text).trim();
  const detail = separator >= 0 ? text.slice(separator + 1).trim() : '';
  if (code === 'EDL_HANDOFF_IS_LOSSY_FOR_MULTI_TRACK_COMPOSITES_AND_SUBTITLES') return '复杂多轨合成和字幕不会完整写入剪辑表，请在 Resolve 中复核。';
  if (code === 'FCPXML_HANDOFF_PRESERVES_PRIMARY_VIDEO_AND_AUDIO_TRACKS_ONLY') return '发送时仅保留主视频和音频轨道，附加轨道需在 Resolve 中补回。';
  if (code === 'SUBTITLE_TRACK_REQUIRES_SEPARATE_SIDECAR_IN_RESOLVE') return '字幕需要作为独立文件在 Resolve 中导入。';
  if (code === 'MEDIA_RIGHTS_UNSPECIFIED') return `素材“${detail || '未命名素材'}”尚未确认发布授权。`;
  if (code === 'MEDIA_MISSING' || code === 'MEDIA_URI_MISSING') return `素材“${detail || '未命名素材'}”缺失，请重新关联后再发送。`;
  if (code === 'MEDIA_OUTSIDE_WORKSPACE') return `素材“${detail || '未命名素材'}”不在当前工作区，无法安全发送。`;
  if (code === 'MEDIA_HASH_MISMATCH') return `素材“${detail || '未命名素材'}”内容已变化，请重新准备精剪包。`;
  if (code === 'MEDIA_HASH_READ_FAILED') return `无法校验素材“${detail || '未命名素材'}”的完整性。`;
  if (code === 'REVISION_CONFLICT') return '时间线版本已经更新，请重新准备精剪包后再继续。';
  if (code === 'TIMELINE_HASH_CONFLICT') return '时间线内容已变化，请重新准备精剪包后再继续。';
  if (code.startsWith('HANDOFF_MANIFEST_') || code === 'HANDOFF_IDENTITY_MISMATCH') return '精剪包清单已变化或无法读取，请重新准备精剪包。';
  if (code === 'HANDOFF_BLOCKED') return '精剪包尚未通过准备校验，请处理问题后重新准备。';
  if (code.startsWith('HANDOFF_FILE')) return '精剪包交换文件已变化或缺失，请重新准备精剪包。';
  if (code === 'TIMELINE_MISSING') return '还没有保存可发送的时间线。';
  if (code === 'OTIO_EFFECTS_IGNORED') return '部分特效未包含在回导时间线中，请在 Resolve 中复核。';
  return text;
}
