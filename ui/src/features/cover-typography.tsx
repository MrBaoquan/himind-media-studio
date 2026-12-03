import type {CoverLayer, CoverTextOverride, CoverTypography} from '../utils/cover-preview';

const fonts = [
  ['zcool-xiaowei', '站酷小薇体'],
  ['ma-shan-zheng', '马善政毛笔楷书'],
  ['long-cang', '龙藏体'],
] as const;

export function CoverTypographyFields({value, brandAvailable, selectedLayer, onSelectLayer, onChange}: {
  value: CoverTypography;
  brandAvailable: boolean;
  selectedLayer: CoverLayer;
  onSelectLayer: (layer: CoverLayer) => void;
  onChange: (value: CoverTypography) => void;
}) {
  const layer = brandAvailable ? selectedLayer : 'title';
  const text = value[layer] || {};
  const layerLabel = layer === 'title' ? '主标题' : '品牌字';

  function updateText(patch: Partial<CoverTextOverride>) {
    const updated = {...text, ...patch};
    onChange({...value, [layer]: Object.values(updated).some(item => item !== undefined && item !== '') ? updated : undefined});
  }

  return (
    <fieldset className="cover-typography">
      <legend>文字样式</legend>
      {brandAvailable ? <label>文字对象<select className="field" value={layer} onChange={event => onSelectLayer(event.target.value === 'brand' ? 'brand' : 'title')}>
        <option value="title">主标题</option>
        <option value="brand">品牌字</option>
      </select></label> : null}
      <label>字体<select aria-label={`${layerLabel}字体`} className="field" value={text.font || ''} onChange={event => updateText({font: event.target.value || undefined})}>
        <option value="">模板字体</option>
        {fonts.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
      </select></label>
      <div className="cover-typography-numbers">
        {([
          ['font_size', '字号', 'px', 16, 240],
          ['x', '横向', '%', 10, 90],
          ['y', '纵向', '%', 3, 90],
        ] as const).map(([key, label, unit, min, max]) => (
          <label key={key}>{label} {unit}
            <input className="field" type="number" aria-label={`${layerLabel}${label} ${unit}`} placeholder="默认" min={min} max={max} step={1}
              value={text[key] ?? ''} onChange={event => updateText({[key]: event.target.value === '' ? undefined : event.target.valueAsNumber})} />
          </label>
        ))}
      </div>
      <div className="cover-typography-actions">
        <label className="cover-plain-background"><input type="checkbox" checked={Boolean(value.plain_background)} onChange={event => onChange({...value, plain_background: event.target.checked})} />无渐变底图</label>
        <button type="button" className="btn" disabled={!value[layer]} onClick={() => onChange({...value, [layer]: undefined})}>恢复默认</button>
      </div>
    </fieldset>
  );
}
