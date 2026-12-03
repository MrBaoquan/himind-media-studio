import {useEffect, useRef, useState, type PointerEvent as ReactPointerEvent, type RefObject} from 'react';
import type {Timeline, TimelineTransform} from './types';
import {monitorBuffersAt} from './monitor-pictures';
import {monitorOverlayGeometry, monitorOverlayTransform} from './monitor-framing';
import {bindPointerGesture} from './pointer-gesture';
import {dragPicturePosition} from './picture-drag';
import {pictureCorners, pictureCornerLabels, resizePictureTransform, type PictureCorner} from './picture-resize';

export type PicturePreview = {id: string; transform: TimelineTransform} | null;

export function MonitorPictureLayer({timeline, frame, stage, sizes, selected, disabled, onSelect, onUpdate, onPreview}: {
  timeline: Timeline; frame: number; stage: RefObject<HTMLDivElement | null>;
  sizes: Record<string, {width: number; height: number}>; selected: string; disabled: boolean;
  onSelect?: (id: string) => void; onUpdate?: (id: string, transform: TimelineTransform) => void;
  onPreview: (preview: PicturePreview) => void;
}) {
  const dispose = useRef<(() => void) | null>(null);
  const [preview, setPreview] = useState<{id: string; transform: TimelineTransform; guideX?: number | null; guideY?: number | null} | null>(null);
  useEffect(() => {
    dispose.current?.(); dispose.current = null; setPreview(null); onPreview(null);
    return () => {dispose.current?.(); dispose.current = null; onPreview(null);};
  }, [timeline, frame, disabled, onPreview]);
  if (disabled || !onSelect || !onUpdate) return null;
  return <div className="program-monitor-picture-layer" data-testid="monitor-picture-layer">
    {monitorBuffersAt(timeline, frame).filter(item => item.active && !item.primary && (item.clip.opacity ?? 1) > 0).map(({clip, track}) => {
      const source = sizes[clip.id];
      if (!source?.width || !source.height) return null;
      const locked = Boolean(track.locked || clip.locked);
      const transform = preview?.id === clip.id ? preview.transform : clip.transform;
      const startResize = (event: ReactPointerEvent<HTMLButtonElement>, corner: PictureCorner) => {
        if (event.button !== 0 || locked || !stage.current) return;
        event.stopPropagation(); event.preventDefault(); event.currentTarget.focus({preventScroll: true}); dispose.current?.();
        const rect = stage.current.getBoundingClientRect();
        const bounds = {width: rect.width, height: rect.height, source, canvas: timeline.canvas};
        const start = {x: event.clientX, y: event.clientY};
        const origin = clip.transform ?? {};
        let moved = false, next = origin;
        const clear = () => {dispose.current = null; setPreview(null); onPreview(null);};
        dispose.current = bindPointerGesture({target: event.currentTarget, pointerId: event.pointerId, kind: 'picture-resize',
          move: pointer => {
            const delta = {x: pointer.clientX - start.x, y: pointer.clientY - start.y};
            if (!moved && Math.hypot(delta.x, delta.y) < 3) return;
            moved = true; next = resizePictureTransform(origin, delta, bounds, corner, pointer.altKey);
            setPreview({id: clip.id, transform: next}); onPreview({id: clip.id, transform: next});
          },
          commit: () => {
            clear();
            if (moved && (Math.abs((next.scale ?? .35) - (origin.scale || .35)) > .00001
              || Math.abs((next.position_x ?? 0) - (origin.position_x ?? 0)) > .00001
              || Math.abs((next.position_y ?? 0) - (origin.position_y ?? 0)) > .00001)) onUpdate(clip.id, next);
          }, cancel: clear});
      };
      return <div key={clip.id} className="program-monitor-picture-box" style={{...monitorOverlayGeometry(source, timeline.canvas, transform), transform: monitorOverlayTransform(transform)}}>
        <button type="button" className="program-monitor-picture" aria-label={`画中画：${track.id}`} aria-pressed={selected === clip.id} aria-disabled={locked}
        data-active={selected === clip.id} data-locked={locked} data-picture-clip={clip.id}
        title={locked ? '画中画已锁定，解锁后可调整' : '拖动位置 · 角点等比缩放 · Esc 取消'}
        onClick={event => {event.stopPropagation(); onSelect(clip.id);}}
        onPointerDown={event => {
          if (event.button !== 0) return;
          event.stopPropagation(); onSelect(clip.id);
          if (locked || !stage.current) return;
          event.preventDefault(); event.currentTarget.focus({preventScroll: true}); dispose.current?.();
          const rect = stage.current.getBoundingClientRect(), picture = event.currentTarget.getBoundingClientRect();
          const start = {x: event.clientX, y: event.clientY};
          const origin = {x: clip.transform?.position_x ?? 0, y: clip.transform?.position_y ?? 0};
          const bounds = {width: rect.width, height: rect.height, pictureWidth: picture.width, pictureHeight: picture.height};
          let moved = false, position = {...origin, guideX: null as number | null, guideY: null as number | null};
          const clear = () => {dispose.current = null; setPreview(null); onPreview(null);};
          dispose.current = bindPointerGesture({target: event.currentTarget, pointerId: event.pointerId, kind: 'picture-drag',
            move: pointer => {
              const delta = {x: pointer.clientX - start.x, y: pointer.clientY - start.y};
              if (!moved && Math.hypot(delta.x, delta.y) < 3) return;
              moved = true; position = dragPicturePosition(origin, delta, bounds, pointer.altKey);
              const next = {...clip.transform, position_x: position.x, position_y: position.y};
              setPreview({id: clip.id, transform: next, guideX: position.guideX, guideY: position.guideY}); onPreview({id: clip.id, transform: next});
            },
            commit: () => {
              clear();
              if (moved && (Math.abs(position.x - origin.x) > .00001 || Math.abs(position.y - origin.y) > .00001)) {
                onUpdate(clip.id, {...clip.transform, position_x: position.x, position_y: position.y});
              }
            }, cancel: clear});
        }} />
        {selected === clip.id && !locked ? pictureCorners.map(corner => <button key={corner} type="button" className="program-monitor-picture-handle" data-corner={corner}
          aria-label={`画中画${pictureCornerLabels[corner]}缩放`} title={`${pictureCornerLabels[corner]}等比缩放 · Alt 围绕中心 · Esc 取消`}
          onPointerDown={event => startResize(event, corner)} onClick={event => event.stopPropagation()} />) : null}
      </div>;
    })}
    {preview?.guideX != null ? <i className="monitor-text-guide monitor-text-guide-x" data-testid="picture-guide-x" style={{left: `${preview.guideX * 100}%`}} /> : null}
    {preview?.guideY != null ? <i className="monitor-text-guide monitor-text-guide-y" data-testid="picture-guide-y" style={{top: `${preview.guideY * 100}%`}} /> : null}
  </div>;
}
