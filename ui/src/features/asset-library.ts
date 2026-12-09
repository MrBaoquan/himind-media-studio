import type {AssetPack, AssetResource} from '../types';

export type AssetPackCategory = 'style' | 'cover' | 'media' | 'other';

function isTemplateResource(resource: AssetResource): boolean {
  return resource.type === 'template' || resource.role === 'render-template';
}

function isPreviewResource(resource: AssetResource): boolean {
  return resource.id === 'preview' || resource.id === 'preview_loop' || resource.role === 'preview' || resource.role === 'preview_loop';
}

export function assetPackCategory(pack: AssetPack): AssetPackCategory {
  if ((pack.resources ?? []).some((resource) => resource.type === 'template' && (
    (resource.role === 'cover-template' && resource.runtime === 'himind-cover-v1') ||
    (resource.role === 'cover-layout' && resource.runtime === 'browser-html')
  ))) return 'cover';
  if ((pack.resources ?? []).some(isTemplateResource)) return 'style';
  if ((pack.resources ?? []).some((resource) => !isPreviewResource(resource) && ['video', 'audio', 'image'].includes(resource.type))) return 'media';
  return 'other';
}

export function assetPackMediaResources(pack: AssetPack): AssetResource[] {
  return (pack.resources ?? []).filter((resource) => !isPreviewResource(resource) && ['video', 'audio', 'image'].includes(resource.type));
}

export function assetPackPrimaryMedia(pack: AssetPack): AssetResource | undefined {
  return assetPackMediaResources(pack).find((resource) => resource.type === 'video' && (resource.role === 'final-cut' || resource.id === 'media'))
    ?? assetPackMediaResources(pack).find((resource) => resource.type === 'video')
    ?? assetPackMediaResources(pack)[0];
}

export function assetPackPreviewResource(pack: AssetPack): AssetResource | undefined {
  return (pack.resources ?? []).find((resource) => resource.id === 'preview_loop' || resource.role === 'preview_loop')
    ?? (pack.resources ?? []).find((resource) => resource.type === 'image' && (resource.role === 'preview' || resource.id === 'preview'));
}

export function assetPackReuseReference(pack: AssetPack): string {
  return `${pack.id}@${pack.version}`;
}

export function assetPackMediaSummary(pack: AssetPack): string {
  const resources = assetPackMediaResources(pack);
  const video = resources.filter((resource) => resource.type === 'video').length;
  const audio = resources.filter((resource) => resource.type === 'audio').length;
  const image = resources.filter((resource) => resource.type === 'image').length;
  return [video ? `${video} 段视频` : '', audio ? `${audio} 段音频` : '', image ? `${image} 张图片` : ''].filter(Boolean).join(' · ') || '媒体资源';
}
