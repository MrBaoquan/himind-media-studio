import type {AssetPack} from '../../types';

export type LutOption = {id: string; packId: string; version: string; resourceId: string; name: string; library: string; license: string; path: string};

export function lutOptions(packs: AssetPack[]): LutOption[] {
  return packs.flatMap(pack => pack.resources.filter(resource => resource.role === 'color-lut' && /\.cube$/i.test(resource.path)).map(resource => ({
    id: `${pack.id}@${pack.version}:${resource.id}`, packId: pack.id, version: pack.version, resourceId: resource.id,
    name: resource.description?.split(' · ')[0]?.split('：')[0] || resource.id.replace(/[-_]/g, ' '),
    library: pack.name, license: pack.license || '许可未标注', path: resource.path,
  }))).sort((a, b) => a.library.localeCompare(b.library) || a.name.localeCompare(b.name));
}

export function lutTarget(option: LutOption): string {
  const parts = [option.packId, option.version, option.resourceId];
  if (parts.some(part => !/^[a-zA-Z0-9][a-zA-Z0-9._-]*$/.test(part))) throw new Error('滤镜资源标识无效，请刷新滤镜库。');
  return `assets/color-luts/${option.packId}/${option.version}/${option.resourceId}.cube`;
}

export function inspectorTabs(kind: string | undefined) {
  return kind === 'audio' ? [['clip', '片段'], ['audio', '音量'], ['speed', '变速']]
    : kind === 'subtitle' ? [['clip', '字幕']]
    : [['clip', '片段'], ['transform', '画面'], ['color', '调色'], ['speed', '变速'], ['transition', '转场']];
}
