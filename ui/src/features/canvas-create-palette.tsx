import {useEffect, useMemo, useRef, useState} from 'react';
import type {DragEvent as ReactDragEvent, KeyboardEvent as ReactKeyboardEvent, PointerEvent as ReactPointerEvent, RefObject} from 'react';
import {Plus, Search, X} from 'lucide-react';
import {fixedOverlayPoint} from '../utils/plugin-viewport';

export type CanvasCreateItem = {
  id: string;
  label: string;
  description: string;
  group: string;
  disabled?: boolean;
  disabledReason?: string;
};

export function CanvasCreatePalette({
  items,
  onSelect,
  onDragStart,
  onPointerDrop,
  onClose,
  returnFocusRef,
}: {
  items: CanvasCreateItem[];
  onSelect: (id: string) => void;
  onDragStart: (event: ReactDragEvent, id: string) => void;
  onPointerDrop: (id: string, clientX: number, clientY: number) => boolean;
  onClose: () => void;
  returnFocusRef: RefObject<HTMLButtonElement | null>;
}) {
  const paletteRef = useRef<HTMLDivElement | null>(null);
  const searchRef = useRef<HTMLInputElement | null>(null);
  const pointerDragRef = useRef<{id: string; startX: number; startY: number; active: boolean} | null>(null);
  const suppressClickRef = useRef(false);
  const [query, setQuery] = useState('');

  const visibleItems = useMemo(() => {
    const needle = query.trim().toLowerCase();
    if (!needle) return items;
    return items.filter((item) => [item.label, item.description, item.group, item.id].some((value) => value.toLowerCase().includes(needle)));
  }, [items, query]);

  const groups = useMemo(() => {
    const order: string[] = [];
    const grouped = new Map<string, CanvasCreateItem[]>();
    for (const item of visibleItems) {
      if (!grouped.has(item.group)) {
        grouped.set(item.group, []);
        order.push(item.group);
      }
      grouped.get(item.group)!.push(item);
    }
    return order.map((label) => ({label, items: grouped.get(label) || []}));
  }, [visibleItems]);

  const itemButtons = () => Array.from(paletteRef.current?.querySelectorAll<HTMLButtonElement>('[data-canvas-create-item]') || []);

  function moveFocus(event: ReactKeyboardEvent<HTMLDivElement>, direction: 'next' | 'previous' | 'first' | 'last') {
    const buttons = itemButtons();
    if (!buttons.length) return;
    event.preventDefault();
    const index = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const next = direction === 'first'
      ? 0
      : direction === 'last'
        ? buttons.length - 1
        : direction === 'next'
          ? index < 0 ? 0 : (index + 1) % buttons.length
          : index <= 0 ? buttons.length - 1 : index - 1;
    buttons[next]?.focus();
  }

  function startPointerDrag(event: ReactPointerEvent<HTMLButtonElement>, item: CanvasCreateItem) {
    if (event.button !== 0 || item.disabled) return;
    pointerDragRef.current = {id: item.id, startX: event.clientX, startY: event.clientY, active: false};
    try {
      event.currentTarget.setPointerCapture(event.pointerId);
    } catch {}
  }

  function movePointerDrag(event: ReactPointerEvent<HTMLButtonElement>, item: CanvasCreateItem) {
    const drag = pointerDragRef.current;
    if (!drag || drag.id !== item.id) return;
    if (!drag.active && Math.hypot(event.clientX - drag.startX, event.clientY - drag.startY) >= 8) {
      drag.active = true;
      suppressClickRef.current = true;
    }
    if (drag.active) event.preventDefault();
  }

  function endPointerDrag(event: ReactPointerEvent<HTMLButtonElement>, item: CanvasCreateItem) {
    const drag = pointerDragRef.current;
    pointerDragRef.current = null;
    try {
      event.currentTarget.releasePointerCapture(event.pointerId);
    } catch {}
    if (!drag || drag.id !== item.id || !drag.active) return;
    event.preventDefault();
    event.stopPropagation();
    const accepted = onPointerDrop(item.id, event.clientX, event.clientY);
    if (accepted) onClose();
  }

  useEffect(() => {
    searchRef.current?.focus();
    const handlePointerDown = (event: PointerEvent) => {
      if (!(event.target instanceof Node) || paletteRef.current?.contains(event.target)) return;
      onClose();
    };
    document.addEventListener('pointerdown', handlePointerDown, true);
    return () => {
      document.removeEventListener('pointerdown', handlePointerDown, true);
      window.setTimeout(() => returnFocusRef.current?.focus(), 0);
    };
  }, [onClose, returnFocusRef]);

  return <div
    ref={paletteRef}
    className="canvas-create-palette"
    role="dialog"
    aria-label="创建画布节点"
    onKeyDown={(event) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        onClose();
        return;
      }
      if (event.key === 'ArrowDown') moveFocus(event, 'next');
      else if (event.key === 'ArrowUp') moveFocus(event, 'previous');
      else if (event.key === 'Home') moveFocus(event, 'first');
      else if (event.key === 'End') moveFocus(event, 'last');
    }}
  >
    <div className="canvas-create-head">
      <div>
        <strong>创建画布节点</strong>
        <span>点击创建到视图中心，或拖到画布指定位置</span>
      </div>
      <button type="button" className="icon-btn h-7 w-7" aria-label="关闭创建面板" onClick={onClose}><X size={12} /></button>
    </div>
    <label className="canvas-create-search">
      <Search size={12} />
      <input
        ref={searchRef}
        value={query}
        onChange={(event) => setQuery(event.target.value)}
        placeholder="搜索节点类型"
        aria-label="搜索画布节点类型"
      />
      <kbd>{visibleItems.length}</kbd>
    </label>
    <div className="canvas-create-scroll">
      {groups.length ? groups.map((group) => <section key={group.label} className="canvas-create-group" aria-label={group.label}>
        <div className="canvas-create-group-label">{group.label}</div>
        {group.items.map((item) => <button
          key={item.id}
          type="button"
          className="canvas-create-item"
          data-canvas-create-item={item.id}
          draggable={false}
          disabled={item.disabled}
          title={item.disabled ? item.disabledReason || item.description : `${item.label} · ${item.description}`}
          onDragStart={(event) => {
            if (item.disabled || pointerDragRef.current?.active) {
              event.preventDefault();
              return;
            }
            suppressClickRef.current = true;
            onDragStart(event, item.id);
          }}
          onDragEnd={onClose}
          onPointerDown={(event) => startPointerDrag(event, item)}
          onPointerMove={(event) => movePointerDrag(event, item)}
          onPointerUp={(event) => endPointerDrag(event, item)}
          onPointerCancel={() => { pointerDragRef.current = null; }}
          onClick={() => {
            if (suppressClickRef.current) {
              suppressClickRef.current = false;
              return;
            }
            onSelect(item.id);
          }}
        >
          <span className="canvas-create-item-icon"><Plus size={12} /></span>
          <span className="canvas-create-item-copy"><strong>{item.label}</strong><small>{item.disabled ? item.disabledReason || item.description : item.description}</small></span>
        </button>)}
      </section>) : <div className="canvas-create-empty">没有匹配的节点类型</div>}
    </div>
  </div>;
}


export function CanvasPortCreateMenu({
  items,
  sourceLabel,
  clientX,
  clientY,
  onSelect,
  onClose,
}: {
  items: CanvasCreateItem[];
  sourceLabel: string;
  clientX: number;
  clientY: number;
  onSelect: (id: string) => void;
  onClose: () => void;
}) {
  const menuRef = useRef<HTMLDivElement | null>(null);
  const previousFocusRef = useRef<HTMLElement | null>(typeof document !== 'undefined' && document.activeElement instanceof HTMLElement ? document.activeElement : null);
  const {left, top} = fixedOverlayPoint(clientX, clientY, 304, 278);

  useEffect(() => {
    menuRef.current?.querySelector<HTMLButtonElement>('[data-port-create-item]')?.focus();
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      event.stopPropagation();
      onClose();
    };
    const closeOnPointerDown = (event: PointerEvent) => {
      if (!(event.target instanceof Node) || menuRef.current?.contains(event.target)) return;
      onClose();
    };
    document.addEventListener('keydown', closeOnEscape, true);
    document.addEventListener('pointerdown', closeOnPointerDown, true);
    return () => {
      document.removeEventListener('keydown', closeOnEscape, true);
      document.removeEventListener('pointerdown', closeOnPointerDown, true);
      window.setTimeout(() => previousFocusRef.current?.focus(), 0);
    };
  }, [onClose]);

  function moveFocus(event: ReactKeyboardEvent<HTMLDivElement>, direction: 'next' | 'previous') {
    const buttons = Array.from(menuRef.current?.querySelectorAll<HTMLButtonElement>('[data-port-create-item]') || []);
    if (!buttons.length) return;
    event.preventDefault();
    const index = buttons.indexOf(document.activeElement as HTMLButtonElement);
    const next = direction === 'next' ? (index + 1) % buttons.length : (index <= 0 ? buttons.length - 1 : index - 1);
    buttons[next]?.focus();
  }

  return <div
    ref={menuRef}
    className="canvas-create-palette canvas-port-create-menu"
    role="dialog"
    aria-label="创建兼容下游节点"
    style={{left, top}}
    onKeyDown={(event) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        onClose();
      } else if (event.key === 'ArrowDown') moveFocus(event, 'next');
      else if (event.key === 'ArrowUp') moveFocus(event, 'previous');
    }}
  >
    <div className="canvas-create-head">
      <div><strong>创建下游节点</strong><span>从「{sourceLabel}」继续，创建后自动连线</span></div>
      <button type="button" className="icon-btn h-7 w-7" aria-label="关闭下游节点面板" onClick={onClose}><X size={12} /></button>
    </div>
    <div className="canvas-create-scroll">
      {items.map((item) => <button
        key={item.id}
        type="button"
        className="canvas-create-item"
        data-port-create-item={item.id}
        onClick={() => onSelect(item.id)}
        title={`${item.label} · ${item.description}`}
      >
        <span className="canvas-create-item-icon"><Plus size={12} /></span>
        <span className="canvas-create-item-copy"><strong>{item.label}</strong><small>{item.description}</small></span>
      </button>)}
    </div>
  </div>;
}
