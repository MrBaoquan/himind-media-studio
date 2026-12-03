import catalog from '../../../../plugins/com.himind.media-workbench/media-workbench/schemas/timeline-fonts.json' with {type: 'json'};
import type {TimelineClip, TimelineTrack} from './types';

export type MediaFont = {family: string; label: string; available: boolean};
export const defaultFontFamily = catalog.default_family;
export function resolveFontFamily(requested: string | undefined, fonts: MediaFont[]): string {
  const available = fonts.filter(font => font.available);
  return available.find(font => font.family === requested)?.family
    ?? available.find(font => font.family === defaultFontFamily)?.family
    ?? available[0]?.family ?? '';
}
export function fontLabel(family: string): string { return catalog.fonts.find(font => font.family === family)?.label ?? family; }
export function captionFontRequest(clip: TimelineClip, track?: TimelineTrack): string { return clip.text_style?.font_family || track?.font_family || ''; }
export function fontCSS(family: string): string { return family ? `${JSON.stringify(family)}, sans-serif` : 'sans-serif'; }
