import {useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import type {KeyboardEvent as ReactKeyboardEvent} from 'react';
import {Search} from 'lucide-react';
import {fixedOverlayPoint} from '../utils/plugin-viewport';
import {
  CANVAS_COMMAND_SECTIONS,
  filterCanvasCommands,
  filterCanvasContributionCommands,
  type CanvasCommandContext,
  type CanvasCommandDefinition,
  type CanvasCommandID,
  type CanvasCommandTarget,
} from './canvas-command-registry';

export type CanvasContextMenuRequest = {
  target: CanvasCommandTarget;
  clientX: number;
  clientY: number;
  worldX: number;
  worldY: number;
  entityID?: string;
};

export function CanvasContextMenu({
  request,
  context,
  includeAdvanced = true,
  additionalCommands = [],
  onSelect,
  onClose,
}: {
  request: CanvasContextMenuRequest;
  context: CanvasCommandContext;
  includeAdvanced?: boolean;
  additionalCommands?: CanvasCommandDefinition[];
  onSelect: (id: CanvasCommandID) => void;
  onClose: () => void;
}) {
  const menuRef = useRef<HTMLDivElement | null>(null);
  const previousFocusRef = useRef<HTMLElement | null>(typeof document !== 'undefined' && document.activeElement instanceof HTMLElement ? document.activeElement : null);
  const [query, setQuery] = useState('');
  const [position, setPosition] = useState({x: request.clientX, y: request.clientY});
  const commands = useMemo(() => [
    ...filterCanvasCommands(request.target, context, query, {includeAdvanced}),
    ...filterCanvasContributionCommands(additionalCommands, request.target, query, {includeAdvanced}),
  ], [request.target, context, query, includeAdvanced, additionalCommands]);
  const grouped = useMemo(() => CANVAS_COMMAND_SECTIONS.map((section) => ({
    ...section,
    commands: commands.filter((command) => command.section === section.id),
  })).filter((section) => section.commands.length), [commands]);

  useLayoutEffect(() => {
    const menu = menuRef.current;
    if (!menu) return;
    const rect = menu.getBoundingClientRect();
    const point = fixedOverlayPoint(request.clientX, request.clientY, rect.width, rect.height);
    setPosition({x: point.left, y: point.top});
  }, [request.clientX, request.clientY, grouped.length]);

  useEffect(() => {

    return () => {
      const active = document.activeElement;
      if (!active || active === document.body || menuRef.current?.contains(active)) previousFocusRef.current?.focus();
    };
  }, []);

  useEffect(() => {
    const closeOnOutside = (event: PointerEvent) => {
      if (!(event.target instanceof Node) || !menuRef.current?.contains(event.target)) onClose();
    };
    const closeOnEscape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        event.stopImmediatePropagation();
        onClose();
      }
    };
    document.addEventListener('pointerdown', closeOnOutside, true);
    document.addEventListener('keydown', closeOnEscape);
    window.addEventListener('resize', onClose);
    window.addEventListener('blur', onClose);
    return () => {
      document.removeEventListener('pointerdown', closeOnOutside, true);
      document.removeEventListener('keydown', closeOnEscape);
      window.removeEventListener('resize', onClose);
      window.removeEventListener('blur', onClose);
    };
  }, [onClose]);

  const choose = (command: CanvasCommandDefinition) => {
    onSelect(command.id);
    onClose();
  };

  const moveMenuFocus = (event: ReactKeyboardEvent<HTMLDivElement>, direction: 'first' | 'last' | 'next' | 'previous') => {
    const items = Array.from(menuRef.current?.querySelectorAll<HTMLButtonElement>('[role="menuitem"]') ?? []);
    if (!items.length) return;
    event.preventDefault();
    const currentIndex = items.indexOf(document.activeElement as HTMLButtonElement);
    let nextIndex = 0;
    if (direction === 'last') nextIndex = items.length - 1;
    else if (direction === 'next') nextIndex = currentIndex < 0 ? 0 : (currentIndex + 1) % items.length;
    else if (direction === 'previous') nextIndex = currentIndex < 0 ? items.length - 1 : (currentIndex - 1 + items.length) % items.length;
    items[nextIndex]?.focus();
  };

  return <div
    ref={menuRef}
    className="canvas-context-menu"
    role="menu"
    aria-label={request.target === 'canvas' ? '画布命令' : request.target === 'node' ? '节点命令' : '连线命令'}
    style={{left: position.x, top: position.y}}
    onContextMenu={(event) => event.preventDefault()}
    onPointerDown={(event) => event.stopPropagation()}
    onKeyDown={(event) => {
      if (event.key === 'ArrowDown') moveMenuFocus(event, 'next');
      else if (event.key === 'ArrowUp') moveMenuFocus(event, 'previous');
      else if (event.key === 'Home') moveMenuFocus(event, 'first');
      else if (event.key === 'End') moveMenuFocus(event, 'last');
    }}
  >
    <label className="canvas-context-search">
      <Search size={12} />
      <input
        autoFocus
        value={query}
        onChange={(event) => setQuery(event.target.value)}
        placeholder="搜索命令"
        aria-label="搜索画布命令"
        aria-controls="canvas-command-list"
      />
    </label>
    <div id="canvas-command-list" className="canvas-context-scroll">
      {grouped.length ? grouped.map((section) => <section key={section.id} className="canvas-context-section" aria-label={section.label}>
        <div className="canvas-context-section-label">{section.label}</div>
        {section.commands.map((command) => <button
          key={command.id}
          type="button"
          role="menuitem"
          className="canvas-context-item"
          data-danger={command.danger ? 'true' : undefined}
          onClick={() => choose(command)}
        >
          <span className="canvas-context-item-copy"><span>{command.label}</span>{command.description ? <small>{command.description}</small> : null}</span>
          {command.shortcut ? <kbd>{command.shortcut}</kbd> : null}
        </button>)}
      </section>) : <div className="canvas-context-empty">没有匹配命令</div>}
    </div>
  </div>;
}






