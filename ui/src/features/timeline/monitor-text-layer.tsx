import {useEffect, useRef, useState, type RefObject} from 'react';
import type {Timeline, TimelineClip, TimelineTextStyle} from './types';
import {activeTextClips, textDefaults} from './text-tools';
import {dragTextPosition, type TextBounds, type TextPoint} from './text-drag';
import {useMediaFonts} from './font-picker';
import {fontCSS, resolveFontFamily} from './media-fonts';

type Drag = {id: string; pointer: number; element: HTMLButtonElement; origin: TextPoint; start: TextPoint; bounds: TextBounds; moved: boolean; position: ReturnType<typeof dragTextPosition>};

export function MonitorTextLayer({timeline, frame, stage, stageWidth, selected, disabled, onSelect, onEdit, onUpdate}: {
  timeline: Timeline; frame: number; stage: RefObject<HTMLDivElement | null>; stageWidth: number;
  selected: string; disabled: boolean; onSelect?: (id: string) => void; onEdit?: (id: string) => void;
  onUpdate?: (id: string, style: TimelineTextStyle) => void;
}) {
  const drag = useRef<Drag | null>(null);
  const fonts = useMediaFonts();
  const [preview, setPreview] = useState<{id: string; position: ReturnType<typeof dragTextPosition>} | null>(null);
  const editable = Boolean(onSelect && onUpdate) && !disabled;
  const locked = (clip: TimelineClip) => Boolean(clip.locked || timeline.tracks.find(t => t.id === clip.track_id)?.locked);
  function cancel() {
    const current = drag.current; drag.current = null; setPreview(null);
    if (current) delete current.element.dataset.editorGesture;
    if (current?.element.hasPointerCapture(current.pointer)) current.element.releasePointerCapture(current.pointer);
  }
  useEffect(() => {
    const escape = (event: KeyboardEvent) => {
      if (event.key === 'Escape' && drag.current) {event.preventDefault(); event.stopImmediatePropagation(); cancel();}
    };
    window.addEventListener('keydown', escape, true);
    // A native fullscreen exit or focus loss can arrive before pointerup.
    // Discard the transient position synchronously so release cannot commit it.
    window.addEventListener('blur', cancel);
    window.addEventListener('resize', cancel);
    document.addEventListener('fullscreenchange', cancel, true);
    return () => {
      window.removeEventListener('keydown', escape, true);
      window.removeEventListener('blur', cancel);
      window.removeEventListener('resize', cancel);
      document.removeEventListener('fullscreenchange', cancel, true);
      const current = drag.current; drag.current = null;
      if (current) delete current.element.dataset.editorGesture;
      if (current?.element.hasPointerCapture(current.pointer)) current.element.releasePointerCapture(current.pointer);
    };
  }, []);
  useEffect(() => {cancel();}, [timeline, frame, disabled]);
  return <div className="program-monitor-text-layer" data-testid="monitor-text-layer">
    {activeTextClips(timeline, frame).map(clip => {
      const style = textDefaults(clip.text_style), position = preview?.id === clip.id ? preview.position : {x: style.position_x, y: style.position_y};
      const isLocked = locked(clip);
      return <button key={clip.id} type="button" className="program-monitor-text" data-testid="monitor-text" data-active={editable && selected === clip.id} data-locked={isLocked}
        aria-label={`画面文本：${clip.text}`} aria-pressed={selected === clip.id} aria-disabled={disabled || isLocked}
        tabIndex={editable ? 0 : -1} title={isLocked ? '文本已锁定，解锁后可拖动' : '拖动文本 · Alt 暂停吸附 · 双击编辑 · Esc 取消拖动'}
        style={{left: `${position.x * 100}%`, top: `${position.y * 100}%`, color: style.color, fontFamily: fontCSS(resolveFontFamily(style.font_family, fonts.fonts)), fontSize: style.font_size * stageWidth / 1080, fontWeight: style.bold ? 700 : 400, WebkitTextStrokeWidth: `${2 * stageWidth / 1080}px`, pointerEvents: editable ? 'auto' : 'none'}}
        onClick={event => {event.stopPropagation(); if (editable) onSelect?.(clip.id);}}
        onDoubleClick={event => {event.stopPropagation(); if (editable && !isLocked) onEdit?.(clip.id);}}
        onKeyDown={event => {if (event.key === 'Enter' && editable) {event.preventDefault(); event.stopPropagation(); onEdit?.(clip.id);}}}
        onPointerDown={event => {
          if (event.button !== 0 || !editable) return;
          event.stopPropagation(); onSelect?.(clip.id);
          if (isLocked || !stage.current) return;
          event.preventDefault(); event.currentTarget.focus({preventScroll: true});
          const rect = stage.current.getBoundingClientRect(), text = event.currentTarget.getBoundingClientRect();
          const origin = {x: style.position_x, y: style.position_y};
          const bounds = {width: rect.width, height: rect.height, textWidth: text.width, textHeight: text.height};
          drag.current = {id: clip.id, pointer: event.pointerId, element: event.currentTarget, origin, bounds, start: {x: event.clientX, y: event.clientY}, moved: false, position: {...origin, guideX: null, guideY: null}};
          event.currentTarget.dataset.editorGesture = 'text-drag';
          event.currentTarget.setPointerCapture(event.pointerId);
        }}
        onPointerMove={event => {
          const current = drag.current; if (!current || current.pointer !== event.pointerId) return;
          const delta = {x: event.clientX - current.start.x, y: event.clientY - current.start.y};
          if (!current.moved && Math.hypot(delta.x, delta.y) < 3) return;
          current.moved = true; current.position = dragTextPosition(current.origin, delta, current.bounds, event.altKey);
          setPreview({id: current.id, position: current.position});
        }}
        onPointerUp={event => {
          const current = drag.current; if (!current || current.pointer !== event.pointerId) return;
          drag.current = null; setPreview(null);
          delete current.element.dataset.editorGesture;
          if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId);
          if (current.moved && !locked(clip) && (Math.abs(current.position.x - current.origin.x) > 0.00001 || Math.abs(current.position.y - current.origin.y) > 0.00001)) {
            onUpdate?.(clip.id, {position_x: current.position.x, position_y: current.position.y});
          }
        }} onPointerCancel={cancel} onLostPointerCapture={() => {if (drag.current) cancel();}}>{clip.text}</button>;
    })}
    {preview?.position.guideX != null ? <i className="monitor-text-guide monitor-text-guide-x" data-testid="text-guide-x" style={{left: `${preview.position.guideX * 100}%`}} /> : null}
    {preview?.position.guideY != null ? <i className="monitor-text-guide monitor-text-guide-y" data-testid="text-guide-y" style={{top: `${preview.position.guideY * 100}%`}} /> : null}
  </div>;
}
