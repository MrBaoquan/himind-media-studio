import type {TimelineColor, TimelineColorKeyframe} from './types';

export type ColorValues = Required<Pick<TimelineColor, 'brightness' | 'contrast' | 'saturation' | 'gamma'>>;
const fields = ['brightness', 'contrast', 'saturation', 'gamma'] as const;
function values(input: TimelineColor | TimelineColorKeyframe): ColorValues {
  return {brightness: Math.max(-1, Math.min(1, input.brightness ?? 0)), contrast: (input.contrast ?? 0) > 0 ? input.contrast! : 1,
    saturation: (input.saturation ?? 0) > 0 ? input.saturation! : 1, gamma: (input.gamma ?? 0) > 0 ? input.gamma! : 1};
}
/** Legacy duplicates use their last value; all new edits produce one point per frame. */
export function colorKeyframes(color: TimelineColor): TimelineColorKeyframe[] {
  return [...new Map((color.keyframes ?? []).map(key => [key.frame, key])).values()].sort((a, b) => a.frame - b.frame);
}
export function colorAtFrame(color: TimelineColor, frame: number): ColorValues {
  const keys = colorKeyframes(color);
  if (!keys.length) return values(color);
  if (frame <= keys[0].frame) return values(keys[0]);
  for (let i = 1; i < keys.length; i++) {
    if (frame > keys[i].frame) continue;
    const left = values(keys[i - 1]), right = values(keys[i]), amount = (frame - keys[i - 1].frame) / (keys[i].frame - keys[i - 1].frame);
    return Object.fromEntries(fields.map(field => [field, Math.round((left[field] + (right[field] - left[field]) * amount) * 1e6) / 1e6])) as ColorValues;
  }
  return values(keys[keys.length - 1]);
}
export function setColorKeyframe(color: TimelineColor, frame: number, patch: Partial<ColorValues> = {}): TimelineColor {
  const next = {frame, ...colorAtFrame(color, frame), ...patch};
  return {...color, keyframes: [...colorKeyframes(color).filter(key => key.frame !== frame), next].sort((a, b) => a.frame - b.frame)};
}
export function removeColorKeyframe(color: TimelineColor, frame: number): TimelineColor {
  const keys = colorKeyframes(color).filter(key => key.frame !== frame);
  return keys.length ? {...color, keyframes: keys} : clearColorKeyframes(color, frame);
}
export function clearColorKeyframes(color: TimelineColor, frame: number): TimelineColor {
  return {...color, ...colorAtFrame(color, frame), keyframes: undefined};
}
