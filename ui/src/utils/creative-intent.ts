const record = (value: unknown): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
const array = (value: unknown): any[] => Array.isArray(value) ? value : [];

// Creation intent belongs to the content; a browser renderer can also render drama.
export function isCodeAnimationCreative(value: unknown): boolean {
  const creative = record(value), brief = record(creative.brief), production = record(creative.production);
  const path = String(brief.creative_path || '');
  if (['drama', 'mv', 'source_cut', 'style_transfer'].includes(path)) return false;
  if (path === 'code_animation') return true;
  const scenes = [...array(creative.scenes), ...array(record(production.data).scenes)];
  const shots = array(record(creative.storyboard).shots);
  const hasDramaStructure = scenes.some((scene) => array(scene.character_ids).length || array(scene.dialogue).length)
    || shots.some((shot) => array(shot.character_ids).length || shot.provider === 'ai.video');
  if (hasDramaStructure) return false;
  return production.mode === 'code' || production.renderer === 'browser-code';
}
