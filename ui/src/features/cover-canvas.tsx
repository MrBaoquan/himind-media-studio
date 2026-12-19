import {useEffect, useRef, useState, type CSSProperties, type PointerEvent} from 'react';
import {coverCanvasLayer, coverCanvasLayerNames, coverCanvasLayers, coverDragPosition, coverLayerBounds, type CoverBox, type CoverCanvasLayer, type CoverLayer} from '../utils/cover-preview';
import {bindPointerGesture} from './timeline/pointer-gesture';

type Position = {x: number; y: number};
type LayerBounds = NonNullable<ReturnType<typeof coverLayerBounds>>;

export function CoverCanvas({background, layers, boxes, width, height, focus, focusX = 50, raw, revision, selected, onSelect, onMove, canMove}: {
  background: string;
  layers: {role: CoverLayer; line?: number; data_url: string}[];
  boxes: CoverBox[];
  width: number;
  height: number;
  focus: number;
  focusX?: number;
  raw: boolean;
  revision?: string;
  selected: CoverCanvasLayer;
  onSelect: (layer: CoverCanvasLayer) => void;
  onMove: (layer: CoverCanvasLayer, position: Position) => void;
  canMove: (layer: CoverCanvasLayer) => boolean;
}) {
  const stage = useRef<HTMLDivElement>(null);
  const disposeGesture = useRef<(() => void) | undefined>(undefined);
  const [moving, setMoving] = useState<{layer: string; delta: Position}>();
  const [committed, setCommitted] = useState<{revision?: string; layer: string; delta: Position}>();
  useEffect(() => () => disposeGesture.current?.(), []);

  function position(bounds: LayerBounds, delta: Position) {
    const anchor = bounds.align === 'left' ? bounds.x : bounds.align === 'right' ? bounds.x + bounds.width : bounds.centerX;
    const start = {x: anchor / width * 100, y: bounds.y / height * 100};
    const at = coverDragPosition(start, delta, bounds, {width, height});
    return {at, delta: {x: at.x - start.x, y: at.y - start.y}};
  }

  function startDrag(event: PointerEvent<HTMLButtonElement>, layer: CoverCanvasLayer, bounds: LayerBounds) {
    if (event.button !== 0 || !event.isPrimary) return;
    const area = stage.current?.getBoundingClientRect();
    if (!area?.width || !area.height) return;
    event.currentTarget.focus({preventScroll: true});
    onSelect(layer);
    const origin = {x: event.clientX, y: event.clientY};
    let destination: ReturnType<typeof position> | undefined;
    disposeGesture.current?.();
    const clear = () => {disposeGesture.current = undefined; setMoving(undefined);};
    disposeGesture.current = bindPointerGesture({
      target: event.currentTarget, pointerId: event.pointerId, kind: 'cover-text',
      move: pointer => {
        const dx = pointer.clientX - origin.x, dy = pointer.clientY - origin.y;
        if (!destination && Math.hypot(dx, dy) < 3) return;
        const next = position(bounds, {x: dx / area.width * 100, y: dy / area.height * 100});
        destination = next;
        setMoving({layer, delta: next.delta});
      },
      commit: () => {
        if (destination) {
          setCommitted({revision, layer, delta: destination.delta});
          onMove(layer, destination.at);
        }
        clear();
      },
      cancel: clear,
    });
  }

  function layerDelta(role: string) {
    if (moving?.layer === role) return moving.delta;
    if (committed?.layer === role && committed.revision === revision) return committed.delta;
    return {x: 0, y: 0};
  }

  return <div className="cover-canvas" ref={stage} data-testid="cover-canvas"
    style={{aspectRatio: `${width} / ${height}`, '--cover-ratio': width / height} as CSSProperties}>
    <img src={background} alt="封面预览" draggable={false} style={raw ? {objectFit: 'cover', objectPosition: `${focusX}% ${focus}%`} : undefined} />
    {layers.map(layer => {
      const id = coverCanvasLayer(layer);
      const delta = layerDelta(id);
      return <img key={id} src={layer.data_url} alt="" draggable={false} className="cover-canvas-layer" style={{transform: `translate(${delta.x}%, ${delta.y}%)`}} />;
    })}
    {coverCanvasLayers.map(layer => {
      const bounds = coverLayerBounds(boxes, layer);
      if (!bounds || !canMove(layer) || !layers.some(item => coverCanvasLayer(item) === layer)) return null;
      const delta = layerDelta(layer);
      return <button key={layer} type="button" className="cover-canvas-target" aria-label={`移动${coverCanvasLayerNames[layer]}`} aria-pressed={selected === layer}
        style={{left: `${bounds.x / width * 100 + delta.x}%`, top: `${bounds.y / height * 100 + delta.y}%`, width: `${bounds.width / width * 100}%`, height: `${bounds.height / height * 100}%`}}
        onClick={() => onSelect(layer)}
        onPointerDown={event => startDrag(event, layer, bounds)}
        onKeyDown={event => {
          const step = event.shiftKey ? 5 : 1;
          const delta = {x: (event.key === 'ArrowRight' ? step : event.key === 'ArrowLeft' ? -step : 0), y: (event.key === 'ArrowDown' ? step : event.key === 'ArrowUp' ? -step : 0)};
          if (!delta.x && !delta.y) return;
          event.preventDefault();
          event.stopPropagation();
          onSelect(layer);
          onMove(layer, position(bounds, delta).at);
        }} />;
    })}
  </div>;
}
