import {useEffect, useState, useSyncExternalStore} from 'react';
import {RotateCcw} from 'lucide-react';
import {callCapability} from '../../api/capability';
import {defaultFontFamily, fontLabel, resolveFontFamily, type MediaFont} from './media-fonts';
import type {Timeline} from './types';

type FontState = {fonts: MediaFont[]; loading: boolean; loaded: boolean; error: string};
let snapshot: FontState = {fonts: [], loading: false, loaded: false, error: ''};
const listeners = new Set<() => void>();
const subscribe = (listener: () => void) => {listeners.add(listener); return () => {listeners.delete(listener);};};
function publish(next: FontState) {snapshot = next; listeners.forEach(listener => listener());}
async function loadFonts() {
  if (snapshot.loading) return;
  publish({...snapshot, loading: true, error: ''});
  try {
    const result = await callCapability<{fonts: MediaFont[]}>('media.workbench.font.list', {});
    if (!Array.isArray(result?.fonts)) throw new Error('invalid font catalog');
    publish({fonts: result.fonts, loading: false, loaded: true, error: ''});
  } catch {publish({...snapshot, loading: false, loaded: true, error: '字体列表读取失败，请重试。'});}
}
export function useMediaFonts() {
  const state = useSyncExternalStore(subscribe, () => snapshot);
  useEffect(() => {if (!snapshot.loaded && !snapshot.loading) void loadFonts();}, []);
  return state;
}
export function FontPicker({value, label, disabled = false, onChange}: {value: string; label: string; disabled?: boolean; onChange: (family: string) => void}) {
  const state = useMediaFonts(), actual = resolveFontFamily(value, state.fonts);
  const missing = value && !state.fonts.some(font => font.family === value && font.available);
  return <div className="timeline-font-picker">
    <label className="inspector-field"><span>{label}</span><select className="field" aria-label={label} value={value} disabled={disabled || state.loading || Boolean(state.error) || !actual} onChange={event => {if (event.target.value !== value) onChange(event.target.value);}}>
      <option value="">默认（{fontLabel(defaultFontFamily)}）</option>
      {value && !state.fonts.some(font => font.family === value) ? <option value={value} disabled>{value}（不可用）</option> : null}
      {state.fonts.map(font => <option key={font.family} value={font.family} disabled={!font.available}>{font.label}{font.available ? '' : '（未安装）'}</option>)}
    </select></label>
    <div className="timeline-font-status">
      <span className="inspector-hint" role={state.error || (state.loaded && !actual) ? 'alert' : undefined}>{!state.loaded || state.loading ? '正在读取字体…' : state.error || (!actual ? '没有可用字体，请安装微软雅黑、黑体或宋体。' : missing || (!value && actual !== defaultFontFamily) ? `${fontLabel(value || defaultFontFamily)}不可用，使用${fontLabel(actual)}。` : `预览与导出：${fontLabel(actual)}`)}</span>
      <button type="button" className="text-icon-control" aria-label={`刷新${label}列表`} title="刷新已安装字体" disabled={state.loading} onClick={() => void loadFonts()}><RotateCcw size={13} /></button>
    </div>
  </div>;
}
export function CaptionTrackFont({timeline, selectedIds, busy, onChange}: {timeline: Timeline; selectedIds: string[]; busy: boolean; onChange: (trackId: string, family: string) => void}) {
  const tracks = timeline.tracks.filter(track => track.kind === 'subtitle' && track.role !== 'text');
  const [chosen, setChosen] = useState('');
  const track = tracks.find(track => track.id === chosen) ?? tracks.find(track => track.clips.some(clip => selectedIds.includes(clip.id))) ?? tracks[0];
  if (!track) return null;
  const locked = Boolean(track.locked || track.clips.some(clip => clip.locked));
  return <section className="timeline-caption-font" aria-label="字幕轨道字体设置">
    {tracks.length > 1 ? <label className="inspector-field"><span>字幕轨道</span><select className="field" aria-label="字幕字体轨道" value={track.id} onChange={event => setChosen(event.target.value)}>{tracks.map(item => <option key={item.id} value={item.id}>{item.name || item.id}</option>)}</select></label> : null}
    <FontPicker label="字幕轨道字体" value={track.font_family || ''} disabled={busy || locked} onChange={family => onChange(track.id, family)} />
    {locked ? <p className="inspector-hint">轨道或字幕已锁定，请先解锁再修改字体。</p> : null}
  </section>;
}
