const templateNames: Record<string, string> = {
  'promo-video': '产品宣传片',
  'leaderboard-tech': '排行榜 · 科技蓝',
  'leaderboard-map-trend': '排行榜 · 地图趋势',
  'photo-narrative': '图片叙事',
  'gdp-map-story': '地图数据故事',
  'route-growth': '路网生长',
  'big-number': '数字冲击',
  compare: '数据对比',
  quote: '引语卡',
  storyboard: '多镜头成片',
  'bar-race': '时序竞速',
  timeline: '时间线',
  choropleth: '分级填色地图',
  composition: '占比构成',
  flow: '流程链路',
  'sankey-flow': '桑基流向图',
};

const styleNames: Record<string, string> = {
  'promo-cinema': '产品宣传片 · 电影感',
  'tech-blue': '科技蓝',
  'minimal-white': '极简白',
  'culture-ink': '徽墨',
};

const shotNames: Record<string, string> = {
  'promo-video': '产品叙事',
  'big-number': '数字冲击',
  compare: '数据对比',
  quote: '引语卡',
  timeline: '时间线',
  choropleth: '地图分布',
  composition: '占比构成',
  flow: '流程链路',
  'sankey-flow': '流向分解',
  'route-growth': '路线生长',
  shot: '镜头',
};

const structureNames: Record<string, string> = {
  'single-shot': '单镜头',
  'multi-shot': '多镜头',
  storyboard: '分镜叙事',
  'hook-proof-payoff': '钩子 · 论证 · 收束',
};

const roleNames: Record<string, string> = {
  hook: '开场钩子',
  proof: '证据论证',
  payoff: '结论收束',
  intro: '导入',
  body: '主体',
  outro: '收尾',
  shot: '镜头',
};

const dataKeyNames: Record<string, string> = {
  brand: '品牌信息',
  scenes: '场景内容',
  tagline: '核心宣传语',
  cta: '行动召唤',
  items: '数据项',
  regions: '地区数据',
  routes: '路线数据',
  metrics: '指标数据',
};

const jobStatusNames: Record<string, string> = {
  queued: '排队中',
  running: '进行中',
  completed: '已完成',
  failed: '已失败',
  error: '已失败',
  cancelled: '已取消',
  canceled: '已取消',
  succeeded: '已完成',
  success: '已完成',
  complete: '已完成',
  done: '已完成',
};

const jobStageNames: Record<string, string> = {
  import: '读取项目',
  plan: '整理分镜',
  preview: '生成审片画面',
  render: '导出成片',
  export: '导出成片',
  audio: '生成配音',
  qa: '成片检查',
  compose: '合成素材',
};

const qualityStatusNames: Record<string, string> = {
  passed: '通过',
  warning: '通过（有提醒）',
  failed: '未通过',
  error: '检查未完成', preflight: '仅文件预检', sampled: '已抽查',
  stale: '需要重新检查',
  ready: '已就绪',
  not_generated: '尚未生成',
};

const levelNames: Record<string, string> = {
  error: '阻断级',
  warn: '提醒',
  warning: '提醒',
  gate: '交付门禁',
  info: '信息',
};

const rendererNames: Record<string, string> = {
  remotion: 'Remotion 视频渲染器',
  hyperframes: 'HyperFrames 渲染器',
  'browser-code': '浏览器代码渲染器',
  browser: '浏览器渲染器',
};

const technicalPattern = /plugin[:\s]|capability[:\s_]|HIMIND_[A-Z_]+|jsonrpc|artifact\.read|artifact\.open|open_mode|unknown property|additionalProperties|\/\.himind-media\/|\.go:\d|\.rs:\d/i;

export function humanizeTemplate(value?: string): string {
  if (!value) return '未选择模板';
  return templateNames[value] ?? value.replace(/[-_]/g, ' ');
}

export function humanizeStyle(value?: string): string {
  if (!value) return '未选择风格';
  return styleNames[value] ?? value.replace(/[-_]/g, ' ');
}

export function humanizeShot(value?: string): string {
  if (!value) return '镜头';
  return shotNames[value] ?? value.replace(/[-_]/g, ' ');
}

export function humanizeStructure(value?: string): string {
  if (!value) return '单镜头';
  return structureNames[value] ?? value.replace(/[-_]/g, ' ');
}

export function humanizeRole(value?: string): string {
  if (!value) return '镜头';
  return roleNames[value] ?? value;
}

export function humanizeDataKey(value: string): string {
  return dataKeyNames[value] ?? value.replace(/[-_]/g, ' ');
}

export function humanizeJobStatus(value?: string): string {
  if (!value) return '无任务';
  return jobStatusNames[value.trim().toLowerCase()] ?? value;
}

export function humanizeJobStage(value?: string): string {
  if (!value) return '创作任务';
  return jobStageNames[value.toLowerCase()] ?? '创作任务';
}

export function humanizeQualityStatus(value?: string): string {
  if (!value) return '未检查';
  return qualityStatusNames[value] ?? value;
}

export function humanizeLevel(value: string): string {
  return levelNames[value] ?? value;
}

export function humanizeRenderer(value?: string): string {
  if (!value) return '视频渲染器';
  return rendererNames[value] ?? value.replace(/[-_]/g, ' ');
}

export function friendlyProjectName(name: string | undefined, id: string, templateId?: string): string {
  const candidate = (name ?? '').trim();
  if (candidate && candidate !== id && !/^[a-z0-9][a-z0-9_-]{5,}$/i.test(candidate)) return candidate;
  return templateId ? humanizeTemplate(templateId) : '未命名项目';
}

export function humanizeMediaKind(kind?: string): string {
  if (!kind) return '媒体';
  if (kind.startsWith('video/')) return '视频';
  if (kind.startsWith('audio/')) return '音频';
  if (kind.startsWith('image/')) return '图片';
  if (kind.startsWith('preview/')) return '预览';
  return '媒体';
}
export function friendlyMediaLabel(input: {id?: string; kind?: string; title?: string; index?: number}): string {
  const kind = input.kind ?? '';
  const title = input.title?.trim();
  if (title) return title;
  if (kind.startsWith('preview/player')) return '动效预览';
  if (kind.startsWith('preview/')) return input.index === undefined ? '审查图' : `审查图 ${input.index + 1}`;
  if (kind.startsWith('video/')) return input.index === undefined ? '成片片段' : `成片片段 ${input.index + 1}`;
  if (kind === 'audio' || kind.startsWith('audio/')) return input.index === undefined ? '音频片段' : `音频片段 ${input.index + 1}`;
  if (kind === 'image' || kind.startsWith('image/')) return input.index === undefined ? '图片素材' : `图片素材 ${input.index + 1}`;
  if (input.id?.startsWith('auto-')) return input.index === undefined ? '镜头片段' : `镜头片段 ${input.index + 1}`;
  if (input.id?.includes('video-artifact')) return input.index === undefined ? '成片片段' : `成片片段 ${input.index + 1}`;
  return input.index === undefined ? '媒体片段' : `媒体片段 ${input.index + 1}`;
}

export function friendlyClipName(clipId: string, kind: string | undefined, index: number, title?: string): string {
  if (title?.trim()) return title.trim();
  if (kind === 'audio' || kind?.startsWith('audio/')) return `音频片段 ${index + 1}`;
  if (kind === 'image' || kind?.startsWith('image/')) return `图片片段 ${index + 1}`;
  if (clipId.startsWith('auto-')) return `镜头片段 ${index + 1}`;
  return `画面片段 ${index + 1}`;
}

export function friendlyError(raw?: string, fallback = '操作没有完成，请刷新后重试。'): string {
  const text = (raw ?? '').trim();
  if (!text) return fallback;
  // The host wraps local renderer failures with the capability/RPC context.
  // Preserve the known recovery message without exposing that wrapper or
  // arbitrary FFmpeg output to the user.
  for (const message of [
    '请选择扩展开发目录之外的文件夹',
    '请选择 HiMind Agent 安装和数据目录之外的项目文件夹',
    '项目已变动，请刷新项目库后重试',
    '项目目录已变动，请刷新项目库后重试',
    '项目链接已变动，请刷新项目库后重试',
    '只有项目库中的独立工程目录支持整项删除',
    '请先移除指向这个目录的原位链接',
    '目录或文件已变动，或经过文件系统链接',
    '目录包含账号或专辑数据',
    '目录包含其他工程或元数据不可读',
    '目录含文件系统链接，请先检查工程目录',
    '目录内另有工程或创作空间',
    '项目还有未结束的任务，请在任务中心处理后重试',
    '无法创建清理目录，请检查文件夹权限后重试',
    '无法移出工程目录，请关闭占用文件的应用后重试',
    '无法移出工程记录，请关闭占用文件的应用后重试',
    '无法移除项目链接，请刷新后重试',
    '请选择序列范围内的帧。',
    '已有画面正在生成，请稍后重试。',
    '当前帧超出导出画面范围；请检查片段空隙与转场后的成片长度。',
    '当前帧没有生成画面，请检查序列与媒体长度。',
    '当前帧生成超过45秒，请减少效果或缩短工程后重试。',
    '没有可用字体，请安装微软雅黑、黑体或宋体后重试。',
  ]) if (text.includes(message)) return message;
  if (text.includes('部分文件恢复失败，请检查清理暂存目录')) return text.slice(text.indexOf('部分文件恢复失败，请检查清理暂存目录'));
  if (text.includes('当前帧生成失败：')) return '当前帧生成失败，请检查素材能否打开，或减少效果后重试。';
  if (/subtitle text contains a blank line that SRT cannot preserve/i.test(text)) {
    return '字幕中有空行，SRT 无法保留。请删除空行后重新导出。';
  }
  if (/timeline has no exportable subtitle cues/i.test(text)) {
    return '没有可导出的字幕。请添加字幕或显示字幕轨道后重新导出。';
  }
  if (/SRT export is limited to 2000 subtitle cues/i.test(text)) {
    return '字幕超过 2000 条，请减少字幕条数后重新导出。';
  }
  if (/SRT export cannot exceed 2 MiB/i.test(text)) {
    return '字幕文件超过 2 MiB，请缩短字幕内容后重新导出。';
  }
  if (/timeline contains an invalid subtitle time range/i.test(text)) {
    return '字幕时间范围无效，请检查字幕的开始和结束时间后重新导出。';
  }
  if (/project has no input\/data\.json/i.test(text)) {
    return '当前项目尚无字幕输入；生成旁白或对齐字幕后再读取。';
  }
  if (/系列已在其他位置更新/.test(text)) {
    return '系列已有较新版本，本次未保存。请下载当前草稿，重新打开系列后核对合并。';
  }
  if (/超过单条上限|artifact\.read|max_bytes|16 MiB/i.test(text)) {
    return '成片或素材较大，加载没有完成。请点“重试”；如果仍然失败，可先打开原片查看。';
  }
  if (/open_mode|unknown property|additionalProperties/i.test(text)) {
    return '暂时无法打开成片。请点“重试”，或刷新项目后再试。';
  }
  if (/artifact not found|not ready|产物不存在|file is missing/i.test(text)) {
    return '找不到这个素材或成片，请刷新项目后重试。';
  }
  if (/plugin invocation limit reached|invocation limit|capacity|too many/i.test(text)) {
    return '本机服务繁忙，刚才的操作没有完成。请稍后重试。';
  }
  if (/database is locked|database is busy|schema initialization is busy|sqlite_(?:busy|locked)/i.test(text)) {
    return '本机服务正在准备数据，刚才的操作没有完成。请重试。';
  }
  if (/timeout|timed out|超时/i.test(text)) {
    return '处理时间过长，任务没有完成。请稍后重试。';
  }
  if (/permission|denied|权限|拒绝访问/i.test(text)) {
    return '没有权限完成这个操作。请确认文件仍可访问，或重新选择工作区。';
  }
  if (technicalPattern.test(text) || text.length > 180) return fallback;
  return text;
}

export function diagnosticText(context: string, raw?: string): string {
  const lines = [
    `操作：${context}`,
    `时间：${new Date().toLocaleString('zh-CN')}`,
    `页面：${typeof location !== 'undefined' ? location.href : 'unknown'}`,
  ];
  if (raw?.trim()) lines.push('', '诊断信息：', raw.trim());
  return lines.join('\n');
}

export async function copyDiagnostic(context: string, raw?: string): Promise<boolean> {
  const text = diagnosticText(context, raw);
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    try {
      const area = document.createElement('textarea');
      area.value = text;
      area.style.position = 'fixed';
      area.style.opacity = '0';
      document.body.appendChild(area);
      area.select();
      const copied = document.execCommand('copy');
      area.remove();
      return copied;
    } catch {
      return false;
    }
  }
}
