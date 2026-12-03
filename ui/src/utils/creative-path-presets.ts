export type CreativePathID = 'mv' | 'drama' | 'explainer' | 'source_cut' | 'style_transfer';

export type CreativePathPreset = {
  id: CreativePathID;
  version: '1.0.0';
  label: string;
  description: string;
  audience: string;
  durationSeconds: string;
  tone: string;
  constraints: string[];
  successCriteria: string[];
  stylePack: string;
  styleVersion: string;
  requiredData: string[];
  requiredAssets: string[];
  qualityGates: string[];
  titlePlaceholder: string;
  topicPlaceholder: string;
};

export const CREATIVE_PATH_PRESETS: CreativePathPreset[] = [
  {
    id: 'mv',
    version: '1.0.0',
    label: 'MV / 歌词视觉',
    description: '歌词、节拍与画面同步',
    audience: '短视频观众 / 音乐内容受众',
    durationSeconds: '30',
    tone: '诗意、克制、有情绪起伏',
    constraints: ['歌词时间必须与音频一致', '关键人物和物件跨镜头保持一致'],
    successCriteria: ['副歌段落有清晰记忆点', '歌词与画面同步', '音乐和画面来源可核对'],
    stylePack: 'lyric-karaoke',
    styleVersion: '1.0.0',
    requiredData: ['scenes', 'lyric_cues', 'source_manifest'],
    requiredAssets: ['music', 'scene_reference'],
    qualityGates: ['safe_area', 'text_bounds', 'text_overlap', 'determinism'],
    titlePlaceholder: '例如：麦地来信',
    topicPlaceholder: '例如：离乡、故乡与回望',
  },
  {
    id: 'drama',
    version: '1.0.0',
    label: '剧情短片',
    description: '角色、冲突与场景连续',
    audience: '剧情短视频观众',
    durationSeconds: '60',
    tone: '有张力、生活化、留白',
    constraints: ['角色身份与服装跨镜头保持连续', '每个场景都要推动冲突或转折'],
    successCriteria: ['起承转合清楚', '角色动机可理解', '连续性检查通过'],
    stylePack: 'comic-panel',
    styleVersion: '1.0.0',
    requiredData: ['scenes', 'characters', 'script'],
    requiredAssets: ['characters', 'locations'],
    qualityGates: ['safe_area', 'determinism'],
    titlePlaceholder: '例如：最后一班回乡车',
    topicPlaceholder: '例如：一次迟到的告别',
  },
  {
    id: 'explainer',
    version: '1.0.0',
    label: '科普 / 数据',
    description: '主张、来源与数据镜头',
    audience: '泛知识用户 / 中学生',
    durationSeconds: '45',
    tone: '好奇、克制、可视化解释',
    constraints: ['不能用常见误解解释', '必须给出来源'],
    successCriteria: ['观众能复述核心机制', '没有事实性错误'],
    stylePack: 'science-sketch',
    styleVersion: '0.1.2',
    requiredData: ['scenes', 'claims', 'sources'],
    requiredAssets: ['sources'],
    qualityGates: ['safe_area', 'text_bounds', 'text_overlap', 'determinism'],
    titlePlaceholder: '例如：天空为什么是蓝色的？',
    topicPlaceholder: '例如：瑞利散射',
  },
  {
    id: 'source_cut',
    version: '1.0.0',
    label: '素材剪辑',
    description: '导入素材、取舍与节奏',
    audience: '需要快速交付的创作者',
    durationSeconds: '30',
    tone: '直接、紧凑、有节奏',
    constraints: ['保留每个来源的大小、摘要与用途', '剪辑不得超出源素材时长'],
    successCriteria: ['关键信息完整', '节奏清楚', '公开输出所需权利已核对'],
    stylePack: 'editorial-minimal',
    styleVersion: '1.0.0',
    requiredData: ['source_media', 'timeline'],
    requiredAssets: ['source_media'],
    qualityGates: ['determinism'],
    titlePlaceholder: '例如：一周现场素材剪辑',
    topicPlaceholder: '例如：活动回顾 / 访谈精剪',
  },
  {
    id: 'style_transfer',
    version: '1.0.0',
    label: '参考风格迁移',
    description: '分析参考，产出原创目标',
    audience: '有明确视觉参考的创作者',
    durationSeconds: '20',
    tone: '贴合参考气质，保留原创内容',
    constraints: ['只迁移抽象视觉规律，不复制参考画面或音频', '目标内容、人物和品牌必须保持原创'],
    successCriteria: ['风格规律可解释', '目标输出通过风格检查', '参考与输出来源权利可核对'],
    stylePack: 'painted-animation',
    styleVersion: '1.0.0',
    requiredData: ['scenes', 'style_profile', 'source_manifest'],
    requiredAssets: ['reference_video', 'scene_reference'],
    qualityGates: ['safe_area', 'determinism'],
    titlePlaceholder: '例如：参考风格迁移测试',
    topicPlaceholder: '例如：把参考视觉迁移到原创产品镜头',
  },
];

export function findCreativePathPreset(id: string): CreativePathPreset | undefined {
  return CREATIVE_PATH_PRESETS.find((preset) => preset.id === id);
}

export function getCreativePathPreset(id: string): CreativePathPreset {
  return findCreativePathPreset(id) ?? CREATIVE_PATH_PRESETS.find((preset) => preset.id === 'explainer')!;
}

export function emptyCreativePathDraft(id = 'explainer') {
  return {
    title: '',
    topic: '',
    goal: '',
    platform: 'douyin',
    ...creativePathPresetFields(id),
  };
}
export function creativePathPresetFields(id: string) {
  const preset = getCreativePathPreset(id);
  return {
    creative_path: preset.id,
    creative_path_preset_version: preset.version,
    audience: preset.audience,
    duration_seconds: preset.durationSeconds,
    tone: preset.tone,
    constraints: preset.constraints.join('\n'),
    success_criteria: preset.successCriteria.join('\n'),
    style_pack: preset.stylePack,
    style_version: preset.styleVersion,
  };
}


export type CrossTypeEvidenceStatus = {
  id: CreativePathID;
  technicalChain: 'verified' | 'partial' | 'missing';
  realSample: 'verified' | 'partial' | 'missing';
  humanApproval: 'pending' | 'verified';
  technicalEvidence: string[];
  sampleEvidence: string[];
  remaining: string[];
  sharedCapabilities: string[];
  exclusiveObjects: string[];
};

export const CROSS_TYPE_EVIDENCE: CrossTypeEvidenceStatus[] = [
  {
    id: 'mv',
    technicalChain: 'verified',
    realSample: 'partial',
    humanApproval: 'pending',
    technicalEvidence: ['R153 TestMVLyricReelReusableAssetEndToEnd', 'R90 Browser-Code render'],
    sampleEvidence: ['《麦地来信》真实稿件与浏览器项目', '参考音频 SourceManifest'],
    remaining: ['同一稿件版本贯穿完整 MV', '真实歌曲音轨', '可公开发布权利', '人工审美确认'],
    sharedCapabilities: ['CreativePackage', 'Take/QA', 'Timeline', 'Reusable Asset'],
    exclusiveObjects: ['歌词节拍', '音频队列', '场景调度'],
  },
  {
    id: 'drama',
    technicalChain: 'verified',
    realSample: 'partial',
    humanApproval: 'pending',
    technicalEvidence: ['R153 TestDramaProductionLineageReadsBackOneCreativeTakeAndReusableAsset', 'R124 drama production lineage'],
    sampleEvidence: ['《AI短剧验收·90秒》真实稿件', '角色连续性与视频 Take'],
    remaining: ['真实 Provider 或真实表演素材', '90 秒完整成片', '人工审片', '发布资格'],
    sharedCapabilities: ['CreativePackage', 'Shot/Take', 'QA', 'Timeline', 'ProductionRecord'],
    exclusiveObjects: ['角色身份锁', '连续性尾帧', '剧情节拍'],
  },
  {
    id: 'explainer',
    technicalChain: 'verified',
    realSample: 'partial',
    humanApproval: 'pending',
    technicalEvidence: ['R153 TestDataChartReelReusableAssetEndToEnd', 'R59 data chart pipeline'],
    sampleEvidence: ['R59 合成数据图表项目', '《天空为什么是蓝色的？》事实主张'],
    remaining: ['最终业务数据源版本', '人工审美确认', '公开与再分发权利'],
    sharedCapabilities: ['CreativePackage', 'Artifact/QA', 'Timeline', 'Reusable Asset'],
    exclusiveObjects: ['事实主张', '来源引用', '数据镜头绑定'],
  },
  {
    id: 'source_cut',
    technicalChain: 'verified',
    realSample: 'partial',
    humanApproval: 'pending',
    technicalEvidence: ['R153 TestSyntheticVideoReusableAssetLineageEndToEnd', 'R64 Take lineage'],
    sampleEvidence: ['R64 合成源视频与 Timeline Take', '来源四范围权限'],
    remaining: ['明确授权的真实下载素材', '人工媒体复核', '真实交付与发布资格'],
    sharedCapabilities: ['SourceManifest', 'Timeline', 'Take/QA', 'Reusable Asset'],
    exclusiveObjects: ['素材区间', '来源使用记录', '剪辑轨'],
  },
  {
    id: 'style_transfer',
    technicalChain: 'verified',
    realSample: 'partial',
    humanApproval: 'pending',
    technicalEvidence: ['R153 TestStyleTransferReusableAssetLineageEndToEnd', 'R73 style transfer generation'],
    sampleEvidence: ['R55 参考视频来源血缘', 'R75 StyleAudit 状态'],
    remaining: ['真实参考视频分析', '真实生成器输出', '人工原创性与质量确认', '权利确认'],
    sharedCapabilities: ['SourceManifest', 'StyleProfile', 'StyleAudit', 'Reusable Asset'],
    exclusiveObjects: ['参考画像', '迁移规则', '原创性风险'],
  },
];

export function crossTypeEvidenceFor(id: string): CrossTypeEvidenceStatus | undefined {
  return CROSS_TYPE_EVIDENCE.find((entry) => entry.id === id);
}

export function crossTypeReadinessSummary(id: string): {label: string; tone: 'ok' | 'warn' | 'dim'} {
  const evidence = crossTypeEvidenceFor(id);
  if (!evidence) return {label: '未登记', tone: 'dim'};
  if (evidence.humanApproval === 'verified' && evidence.realSample === 'verified') return {label: '已验收', tone: 'ok'};
  if (evidence.technicalChain === 'verified') return {label: '技术链已验 · 真实与人工待确认', tone: 'warn'};
  return {label: '待验证', tone: 'dim'};
}
