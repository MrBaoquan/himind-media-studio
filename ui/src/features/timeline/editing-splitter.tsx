import {useEffect, useRef, type KeyboardEvent, type PointerEvent} from 'react';
import {bindPointerGesture} from './pointer-gesture';
import {clampLayout} from './editing-layout';

type Props = {
  label: string;
  controls: string;
  vertical?: boolean;
  inverse?: boolean;
  className: string;
  value: number;
  min: number;
  max: number;
  reset: number;
  pixelsPerUnit?: number;
  unit?: '像素' | '%';
  onPreview: (value: number | null) => void;
  onCommit: (value: number) => void;
};

export function EditingSplitter({label, controls, vertical = true, inverse = false, className, value, min, max, reset, pixelsPerUnit = 1, unit = '像素', onPreview, onCommit}: Props) {
  const cleanup = useRef<(() => void) | null>(null);
  useEffect(() => () => cleanup.current?.(), []);
  const clamp = (next: number) => clampLayout(next, min, max);
  const direction = inverse ? -1 : 1;
  const coordinate = (event: {clientX: number; clientY: number}) => vertical ? event.clientX : event.clientY;
  function begin(event: PointerEvent<HTMLDivElement>) {
    if (event.button !== 0 || cleanup.current) return;
    event.preventDefault();
    event.currentTarget.focus({preventScroll: true});
    const start = coordinate(event);
    let draft = value;
    const clear = () => { cleanup.current = null; onPreview(null); };
    const dispose = bindPointerGesture({
      target: event.currentTarget, pointerId: event.pointerId, kind: 'panel-split',
      move: moveEvent => {
        draft = clamp(value + direction * (coordinate(moveEvent) - start) / pixelsPerUnit);
        onPreview(draft);
      },
      commit: () => { if (draft !== value) onCommit(draft); clear(); },
      cancel: clear,
    });
    cleanup.current = () => {dispose(); clear();};
  }
  function keyDown(event: KeyboardEvent<HTMLDivElement>) {
    const step = unit === '%' ? (event.shiftKey ? 10 : 2) : (event.shiftKey ? 40 : 10);
    const forward = vertical ? 'ArrowRight' : 'ArrowDown';
    const backward = vertical ? 'ArrowLeft' : 'ArrowUp';
    let next: number;
    if (event.key === forward) next = value + direction * step;
    else if (event.key === backward) next = value - direction * step;
    else if (event.key === 'Home') next = min;
    else if (event.key === 'End') next = max;
    else if (event.key === 'Enter') next = reset;
    else return;
    event.preventDefault();
    event.stopPropagation();
    onCommit(clamp(next));
  }
  return <div className={`editing-splitter ${className}`} role="separator" tabIndex={0}
    aria-label={label} aria-controls={controls} aria-orientation={vertical ? 'vertical' : 'horizontal'}
    aria-valuemin={min} aria-valuemax={max} aria-valuenow={value}
    aria-valuetext={`${value} ${unit}${value === min ? '，最小' : value === max ? '，最大' : ''}`}
    title={`${label} · 拖动或按方向键 · 双击或 Enter 恢复默认`}
    data-limit={value === min ? 'min' : value === max ? 'max' : undefined}
    onPointerDown={begin} onKeyDown={keyDown} onDoubleClick={() => onCommit(clamp(reset))}>
    <span className="editing-splitter-value" aria-hidden="true">{value}{unit === '%' ? '%' : ' px'}</span>
  </div>;
}
