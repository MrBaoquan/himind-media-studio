import {CoverColorField, CoverNumberField} from './cover-typography';
import type {CoverStyleOverrides} from '../utils/cover-preview';

export function CoverDecorationFields({value, defaults, hasSeal, plain, onChange}: {
  value: CoverStyleOverrides;
  defaults?: CoverStyleOverrides;
  hasSeal: boolean;
  plain: boolean;
  onChange: (value: CoverStyleOverrides) => void;
}) {
  const base = defaults || {};
  const accent = value.accent ?? base.accent ?? false;
  const grading = value.grade ?? base.grade ?? false;
  const seal = value.seal ?? base.seal ?? false;
  return <details className="cover-adjustments">
    <summary>背景与装饰</summary>
    <div>
      {!plain && <>
        <CoverColorField label="遮罩颜色" object="背景" value={value.veil_color} fallback={base.veil_color || '#000000'}
          onChange={veil_color => onChange({...value, veil_color})} />
        <div className="cover-typography-numbers">
          {([['veil_strength', '遮罩强度（%）', 0], ['veil_center', '遮罩位置（%）', 0], ['veil_spread', '遮罩过渡（%）', 1]] as const)
            .map(([key, label, min]) => <CoverNumberField key={key} label={label} object="背景" min={min} max={100}
              value={value[key]} fallback={base[key] || min} onChange={next => onChange({...value, [key]: next})} />)}
        </div>
        <label className="cover-plain-background"><input type="checkbox" checked={grading} onChange={event => onChange({...value, grade: event.target.checked})} />双色映射</label>
        {grading && <>
          <CoverColorField label="暗部颜色" object="背景" value={value.grade_black} fallback={base.grade_black || '#050a0b'}
            onChange={grade_black => onChange({...value, grade_black})} />
          <CoverColorField label="亮部颜色" object="背景" value={value.grade_white} fallback={base.grade_white || '#ffffff'}
            onChange={grade_white => onChange({...value, grade_white})} />
        </>}
      </>}
      <div className="cover-decoration-toggles">
        {([['frame', '边框'], ['grain', '颗粒'], ['accent', '强调线']] as const).map(([key, label]) =>
          <label key={key} className="cover-plain-background"><input type="checkbox" checked={value[key] ?? base[key] ?? false}
            onChange={event => onChange({...value, [key]: event.target.checked})} />{label}</label>)}
        {hasSeal && <label className="cover-plain-background"><input type="checkbox" checked={seal}
          onChange={event => onChange({...value, seal: event.target.checked})} />印章</label>}
      </div>
      <fieldset className="cover-decoration-layout">
        <legend>文字间距</legend>
        <div className="cover-typography-numbers">
          <CoverNumberField label="副标题间距（%）" object="文字" min={0} max={40}
            value={value.detail_gap} fallback={base.detail_gap} onChange={detail_gap => onChange({...value, detail_gap})} />
          <CoverNumberField label="文字安全区底边（%）" object="文字" min={45} max={96}
            value={value.text_bottom} fallback={base.text_bottom} onChange={text_bottom => onChange({...value, text_bottom})} />
          <CoverNumberField label="颗粒强度（%）" object="背景" min={0} max={100}
            value={value.grain_strength} fallback={base.grain_strength} onChange={grain_strength => onChange({...value, grain_strength})} />
        </div>
      </fieldset>
      {value.frame ?? base.frame ? <fieldset className="cover-decoration-layout">
        <legend>边框</legend>
        <div className="cover-typography-numbers">
          <CoverNumberField label="线宽（px）" object="边框" min={1} max={30} value={value.frame_width} fallback={base.frame_width}
            onChange={frame_width => onChange({...value, frame_width})} />
          <CoverNumberField label="边距（%）" object="边框" min={0} max={20} value={value.frame_inset} fallback={base.frame_inset}
            onChange={frame_inset => onChange({...value, frame_inset})} />
          <CoverNumberField label="不透明度（%）" object="边框" min={0} max={100} value={value.frame_opacity} fallback={base.frame_opacity}
            onChange={frame_opacity => onChange({...value, frame_opacity})} />
        </div>
        <CoverColorField label="边框颜色" object="装饰" value={value.frame_color} fallback={base.frame_color || '#f5f0e9'}
          onChange={frame_color => onChange({...value, frame_color})} />
      </fieldset> : null}
      {accent && <CoverColorField label="强调线颜色" object="装饰" value={value.accent_color} fallback={base.accent_color || '#ffffff'}
        onChange={accent_color => onChange({...value, accent_color})} />}
      {hasSeal && seal && <div className="cover-typography-numbers">
        {([['seal_width', '印章宽度（%）', 1, 40], ['seal_right', '距右侧（%）', 0, 100], ['seal_bottom', '距底部（%）', 0, 100]] as const)
          .map(([key, label, min, max]) => <CoverNumberField key={key} label={label} object="装饰" min={min} max={max}
            value={value[key]} fallback={base[key] || (key === 'seal_width' ? 10 : min)} onChange={next => onChange({...value, [key]: next})} />)}
      </div>}
      {hasSeal && seal && <CoverNumberField label="印章不透明度（%）" object="装饰" min={0} max={100}
        value={value.seal_opacity} fallback={base.seal_opacity || 95}
        onChange={seal_opacity => onChange({...value, seal_opacity})} />}
      <button type="button" className="btn" disabled={!Object.entries(value).some(([key, item]) => key !== 'brand_text' && item !== undefined)}
        onClick={() => onChange({brand_text: value.brand_text})}>恢复模板装饰</button>
    </div>
  </details>;
}
