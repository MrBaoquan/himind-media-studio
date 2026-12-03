export type CanvasGridMode = 'focus' | 'overview' | 'map' | 'detail';

export function atelierCanvasGridStyle(zoom: number, offsetX: number, offsetY: number, mode: CanvasGridMode) {
  const scale = Math.max(.06, Math.min(3, Number(zoom) || 1));
  const minorVisible = mode !== 'map' && scale >= .35;
  const minorSize = Math.max(16, 24 * scale);
  const majorSize = Math.max(42, 120 * scale);
  const minor = 'radial-gradient(circle, rgba(218, 218, 205, .10) 0 .7px, transparent .95px)';
  const major = 'radial-gradient(circle, rgba(218, 218, 205, .18) 0 1px, transparent 1.25px)';
  return {
    backgroundImage: minorVisible ? `${minor}, ${major}` : major,
    backgroundSize: minorVisible ? `${minorSize}px ${minorSize}px, ${majorSize}px ${majorSize}px` : `${majorSize}px ${majorSize}px`,
    backgroundPosition: minorVisible ? `${offsetX}px ${offsetY}px, ${offsetX}px ${offsetY}px` : `${offsetX}px ${offsetY}px`,
    backgroundRepeat: 'repeat',
  };
}
