export const CHARACTER_REQUIRED_VIEWS = ['front', 'three_quarter', 'side', 'back'] as const;
export const CHARACTER_VIEW_LABELS: Record<string, string> = {
  front: '正面',
  three_quarter: '三分之四侧',
  side: '侧面',
  back: '背面',
  full_body: '全身',
  expression: '表情',
  custom: '自定义',
};

type RecordValue = Record<string, any>;

function record(value: unknown): RecordValue {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as RecordValue : {};
}

function text(value: unknown): string {
  return value == null ? '' : String(value).trim();
}

export function characterViewSlots(characterValue: unknown): Array<{view: string; label: string; image: RecordValue}> {
  const character = record(characterValue);
  const views = Array.isArray(character.views) ? character.views.map(record) : [];
  return CHARACTER_REQUIRED_VIEWS.map((view) => ({
    view,
    label: CHARACTER_VIEW_LABELS[view] || view,
    image: views.find((item) => text(item.view) === view) || {},
  }));
}

export function characterCoverageCopy(characterValue: unknown): {label: string; tone: 'ok' | 'warn' | 'error' | 'dim'; percent: number; missing: string[]} {
  const character = record(characterValue);
  const coverage = record(character.coverage);
  const state = text(coverage.state);
  const percent = Math.max(0, Math.min(100, Number(coverage.percent) || 0));
  const missing = Array.isArray(coverage.missing_views) ? coverage.missing_views.map(text).filter(Boolean) : [];
  if (state === 'consistent') return {label: '视图集完整', tone: 'ok', percent, missing};
  if (state === 'needs_review') return {label: '待确认视图', tone: 'warn', percent, missing};
  if (state === 'incomplete') return {label: `缺 ${missing.length || Math.max(0, CHARACTER_REQUIRED_VIEWS.length - Math.round(percent / 25))} 视图`, tone: 'error', percent, missing};
  return {label: '待检查', tone: 'dim', percent, missing};
}

export function characterUsageSummary(characterValue: unknown): {series: number; episodes: number; creatives: number; shots: number; label: string} {
  const usage = record(record(characterValue).usage);
  const series = Number(usage.series_count) || 0;
  const episodes = Number(usage.episode_count) || 0;
  const creatives = Number(usage.creative_count) || 0;
  const shots = Number(usage.shot_count) || 0;
  const parts = [
    series ? `${series} 系列` : '',
    episodes ? `${episodes} 集` : '',
    creatives ? `${creatives} 份创作稿` : '',
    shots ? `${shots} 镜头` : '',
  ].filter(Boolean);
  return {series, episodes, creatives, shots, label: parts.length ? parts.join(' · ') : '尚未使用'};
}

export function characterAssignedToCreative(characterValue: unknown, creativeValue: unknown): boolean {
  const character = record(characterValue);
  const creative = record(creativeValue);
  const id = text(character.id);
  const continuityKey = text(character.continuity_key) || id;
  const items = Array.isArray(record(creative.characters).items) ? record(creative.characters).items.map(record) : [];
  return items.some((item: RecordValue) => {
    const itemID = text(item.id);
    const itemKey = text(item.continuity_key) || itemID;
    const libraryID = text(item.library_character_id);
    return itemID === id || itemKey === continuityKey || libraryID === id;
  });
}

export function characterViewCoverageText(characterValue: unknown): string {
  const coverage = characterCoverageCopy(characterValue);
  return `${coverage.percent}% · ${coverage.label}`;
}

export function characterStatusLabel(value: unknown): string {
  return ({draft: '草稿', approved: '已确认', locked: '已锁定', archived: '已归档'} as Record<string, string>)[text(value) || 'draft'] || '待检查';
}

export function characterReferenceAssets(creativeValue: unknown): Array<{id: string; path: string; label: string}> {
  const creative = record(creativeValue);
  const items = Array.isArray(record(creative.assets).items) ? record(creative.assets).items.map(record) : [];
  const scenes = Array.isArray(record(creative.scenes).items) ? record(creative.scenes).items.map(record) : [];
  const characters = Array.isArray(record(creative.characters).items) ? record(creative.characters).items.map(record) : [];
  return items.filter((asset: RecordValue) => {
    const kind = text(asset.type) || 'image';
    return (text(asset.id) || text(asset.path)) && (kind.includes('image') || kind === 'character_ref' || kind === 'location_ref');
  }).slice(0, 12).map((asset: RecordValue, index: number) => {
    const path = text(asset.path);
    const scene = scenes.find((item: RecordValue) => text(item.id) === text(asset.scene_id));
    const character = characters.find((item: RecordValue) => text(item.id) === text(asset.character_id));
    const label = text(asset.name) || text(asset.title)
      || (text(scene?.location) ? `场景 · ${text(scene.location)}` : '')
      || (text(character?.name) ? `角色 · ${text(character.name)}` : '')
      || path.replace(/\\/g, '/').split('/').pop() || `参考图片 ${index + 1}`;
    return {id: text(asset.id) || path, path, label};
  });
}
