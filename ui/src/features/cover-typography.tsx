import {Bold, Italic, Underline, Square, Blend, RotateCcw} from 'lucide-react';
import {coverLayerNames, type CoverBox, type CoverLayer, type CoverTextOverride, type CoverTypography} from '../utils/cover-preview';

const fontNames: Record<string, string> = {
  'noto-serif': '思源宋体', 'noto-sans': '思源黑体', 'zcool-xiaowei': '站酷小薇体',
  'ma-shan-zheng': '马善政毛笔楷书', 'long-cang': '龙藏体',
};
const effects = [
  ['bold', '加粗', Bold], ['italic', '斜体', Italic], ['underline', '下划线', Underline],
  ['outline', '描边', Square], ['shadow', '阴影', Blend],
] as const;

export function CoverColorField({label, object, value, fallback, onChange}: {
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

export function CoverNumberField({label, object, value, fallback, min, max, onChange}: {
  label: string; object: string; value?: number; fallback?: number; min: number; max: number;
  onChange: (value?: number) => void;
}) {
  const accessibleName = label.startsWith(object) ? label : object + label;
  return <label>{label}
    <input key={JSON.stringify([object, value])} className="field" type="number" aria-label={accessibleName}
      defaultValue={value ?? ''} placeholder={fallback === undefined ? '自动' : String(fallback)} min={min} max={max} step={1}
      onKeyDown={event => {if (event.key === 'Enter') {event.preventDefault(); event.currentTarget.blur();}}}
      onBlur={event => {
        const field = event.currentTarget;
        if (!field.validity.valid) field.value = String(value ?? '');
        else {
          const next = field.value === '' ? undefined : field.valueAsNumber;
          if (next !== value) onChange(next);
        }
      }} />
  </label>;
}

export function CoverTypographyFields({value, defaults, fonts, brandAvailable, boxes, selectedLayer, onSelectLayer, onChange}: {
  value: CoverTypography;
  defaults?: CoverTypography;
  fonts: string[];
  brandAvailable: boolean;
  boxes: CoverBox[];
  selectedLayer: CoverLayer;
  onSelectLayer: (layer: CoverLayer) => void;
  onChange: (value: CoverTypography) => void;
}) {
  const layer = !brandAvailable && selectedLayer === 'brand' ? 'title' : selectedLayer;
  const text = value[layer] || {};
  const base = defaults?.[layer] ?? {};
  const layerLabel = coverLayerNames[layer];
  const renderedColor = boxes.find(box => box.role === layer)?.color;
  const fill = text.color || renderedColor || base.color || '#ffffff';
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
        <option value="">{base.font ? `模板字体（${fontNames[base.font] || base.font}）` : '模板字体'}</option>
        {fonts.map(id => <option key={id} value={id}>{fontNames[id] || id}</option>)}
      </select></label>
      <div className="segmented cover-text-effects" role="group" aria-label={`${layerLabel}字形`}>
        {effects.map(([key, label, Icon]) => {
          const enabled = text[key] ?? base[key] ?? false;
          return <button type="button" className="segmented-item" key={key}
            aria-label={label} title={label} aria-pressed={enabled} data-active={enabled}
            onClick={() => updateText({[key]: !enabled})}><Icon size={16} /></button>;
        })}
      </div>
      <CoverColorField label="文字颜色" object={layerLabel} value={text.color} fallback={base.color || renderedColor || '#ffffff'}
        onChange={color => updateText({color})} />
      {(text.outline ?? base.outline) ? <fieldset className="cover-outline-fields">
        <legend>描边</legend>
        <CoverNumberField label="描边粗细（px）" object={layerLabel} min={1} max={24} value={text.outline_width} fallback={base.outline_width}
          onChange={outline_width => updateText({outline_width})} />
        <CoverColorField label="描边颜色" object={layerLabel} value={text.outline_color} fallback={base.outline_color || (luminance < 125 ? '#ffffff' : '#141414')}
          onChange={outline_color => updateText({outline_color})} />
      </fieldset> : null}
      <div className="cover-typography-numbers">
        {([
          ['font_size', '字号（px）', 16, 240],
          ['x', '横向（%）', 4, 96],
          ['y', '纵向（%）', 3, 92],
          ['width', '最大宽度（%）', 10, 92],
          ['line_height', '行高（%）', 70, 250],
        ] as const).filter(([key]) => layer !== 'brand' || key !== 'line_height').map(([key, label, min, max]) => (
          <CoverNumberField key={key} label={label} object={layerLabel} min={min} max={max} value={text[key]} fallback={base[key]}
            onChange={next => updateText({[key]: next, ...(key === 'x' && next !== undefined ? {align: text.align ?? base.align} : {})})} />
        ))}
      </div>
      <label>整组对齐<select className="field" aria-label={`${layerLabel}整组对齐`} value={text.align || ''}
        onChange={event => updateText({align: (event.target.value || undefined) as CoverTextOverride['align']})}>
        <option value="">跟随模板</option><option value="left">左对齐</option><option value="center">居中</option><option value="right">右对齐</option>
      </select></label>
      {layer !== 'brand' && <CoverColorField label="第二行颜色" object={layerLabel} value={text.accent}
        fallback={text.color || base.accent || fill} onChange={accent => updateText({accent})} />}
      <div className="cover-typography-actions">
        <button type="button" className="btn" disabled={!value[layer]} onClick={() => onChange({...value, [layer]: undefined})}>恢复默认样式</button>
      </div>
    </fieldset>
  );
}
