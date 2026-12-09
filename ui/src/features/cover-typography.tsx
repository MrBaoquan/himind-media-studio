import {Bold, Italic, Underline, Square, Blend, RotateCcw} from 'lucide-react';
import {coverLayerNames, type CoverBox, type CoverLayer, type CoverTextOverride, type CoverTypography} from '../utils/cover-preview';

const fonts = [
  ['zcool-xiaowei', '站酷小薇体'],
  ['ma-shan-zheng', '马善政毛笔楷书'],
  ['long-cang', '龙藏体'],
] as const;
const effects = [
  ['bold', '加粗', Bold], ['italic', '斜体', Italic], ['underline', '下划线', Underline],
  ['outline', '描边', Square], ['shadow', '阴影', Blend],
] as const;

function CoverColorField({label, object, value, fallback, onChange}: {
  label: string;
  object: string;
  value?: string;
  fallback: string;
  onChange: (value?: string) => void;
}) {
  const color = (value || fallback).toLowerCase();
  return <div className="cover-typography-color">
    <label>{label}<input type="color" aria-label={`${object}${label}`} value={color}
      onChange={event => onChange(event.target.value)} /></label>
    <input key={`${object}:${color}`} type="text" className="field" aria-label={`${object}${label}值`}
      defaultValue={color.toUpperCase()} pattern="#?[0-9A-Fa-f]{6}" maxLength={7} spellCheck={false}
      onKeyDown={event => {if (event.key === 'Enter') {event.preventDefault(); event.currentTarget.blur();}}}
      onBlur={event => {
        const field = event.currentTarget;
        const hex = field.value.replace(/^#/, '').toLowerCase();
        if (/^[0-9a-f]{6}$/.test(hex) && `#${hex}` !== color) onChange(`#${hex}`);
        else field.value = color.toUpperCase();
      }} />
    <button type="button" className="btn" title={`恢复默认${label}`} aria-label={`恢复默认${label}`} disabled={!value}
      onClick={() => onChange(undefined)}><RotateCcw size={14} /></button>
  </div>;
}

export function CoverTypographyFields({value, brandAvailable, boxes, selectedLayer, onSelectLayer, onChange}: {
  value: CoverTypography;
  brandAvailable: boolean;
  boxes: CoverBox[];
  selectedLayer: CoverLayer;
  onSelectLayer: (layer: CoverLayer) => void;
  onChange: (value: CoverTypography) => void;
}) {
  const layer = !brandAvailable && selectedLayer === 'brand' ? 'title' : selectedLayer;
  const text = value[layer] || {};
  const layerLabel = coverLayerNames[layer];
  const renderedColor = boxes.find(box => box.role === layer)?.color;
  const fill = text.color || renderedColor || '#ffffff';
  const rgb = Number.parseInt(fill.slice(1), 16);
  const luminance = .2126 * (rgb >> 16) + .7152 * (rgb >> 8 & 255) + .0722 * (rgb & 255);
  const layers: CoverLayer[] = brandAvailable ? ['title', 'detail', 'brand'] : ['title', 'detail'];

  function updateText(patch: Partial<CoverTextOverride>) {
    const updated = {...text, ...patch};
    onChange({...value, [layer]: Object.values(updated).some(item => item !== undefined && item !== '') ? updated : undefined});
  }

  return (
    <fieldset className="cover-typography">
      <legend className="sr-only">文字样式</legend>
      <div className="segmented cover-text-layers" role="group" aria-label="文字对象">
        {layers.map(item => <button type="button" key={item} aria-pressed={layer === item}
          className="segmented-item" data-active={layer === item} onClick={() => onSelectLayer(item)}>{coverLayerNames[item]}样式</button>)}
      </div>
      <label>字体<select aria-label={`${layerLabel}字体`} className="field" value={text.font || ''} onChange={event => updateText({font: event.target.value || undefined})}>
        <option value="">模板字体</option>
        {fonts.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
      </select></label>
      <div className="segmented cover-text-effects" role="group" aria-label={`${layerLabel}字形`}>
        {effects.map(([key, label, Icon]) => <button type="button" className="segmented-item" key={key}
          aria-label={label} title={label} aria-pressed={Boolean(text[key])} data-active={Boolean(text[key])}
          onClick={() => updateText({[key]: text[key] ? undefined : true})}><Icon size={16} /></button>)}
      </div>
      <CoverColorField label="文字颜色" object={layerLabel} value={text.color} fallback={renderedColor || '#ffffff'}
        onChange={color => updateText({color})} />
      {text.outline ? <fieldset className="cover-outline-fields">
        <legend>描边</legend>
        <div className="cover-outline-width">
          <label>粗细（px）<input key={`${layer}:${text.outline_width ?? ''}`} className="field" type="number" placeholder="自动"
            aria-label={`${layerLabel}描边粗细`} title="以 1080 px 宽封面为基准" min={1} max={24} step={1} defaultValue={text.outline_width ?? ''}
            onKeyDown={event => {if (event.key === 'Enter') {event.preventDefault(); event.currentTarget.blur();}}}
            onBlur={event => {
              const field = event.currentTarget;
              if (!field.validity.valid) field.value = String(text.outline_width ?? '');
              else updateText({outline_width: field.value === '' ? undefined : field.valueAsNumber});
            }} /></label>
          <button type="button" className="btn" disabled={!text.outline_width} onClick={() => updateText({outline_width: undefined})}>自动粗细</button>
        </div>
        <CoverColorField label="描边颜色" object={layerLabel} value={text.outline_color} fallback={luminance < 125 ? '#ffffff' : '#141414'}
          onChange={outline_color => updateText({outline_color})} />
      </fieldset> : null}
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
        <button type="button" className="btn" disabled={!value[layer]} onClick={() => onChange({...value, [layer]: undefined})}>恢复默认样式</button>
      </div>
    </fieldset>
  );
}
