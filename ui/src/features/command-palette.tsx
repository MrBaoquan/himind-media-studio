import {useEffect, useMemo, useRef, useState} from 'react';
import {Search, X} from 'lucide-react';
import {firstEnabledCommandIndex, nextEnabledCommandIndex} from '../utils/command-palette-keyboard';

export type CommandItem = {
  id: string;
  label: string;
  keywords?: string;
  shortcut?: string;
  disabled?: boolean;
  reason?: string;
  run: () => void;
};

export function CommandPalette({open, commands, onClose}: {open: boolean; commands: CommandItem[]; onClose: () => void}) {
  const [query, setQuery] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const inputRef = useRef<HTMLInputElement>(null);
  const dialogRef = useRef<HTMLDivElement>(null);
  const previousFocusRef = useRef<HTMLElement | null>(null);
  const onCloseRef = useRef(onClose);
  onCloseRef.current = onClose;

  const filtered = useMemo(() => {
    const value = query.trim().toLowerCase();
    if (!value) return commands;
    return commands.filter((item) => `${item.label} ${item.keywords ?? ''}`.toLowerCase().includes(value));
  }, [commands, query]);
  const selectedIndex = filtered.findIndex(command => command.id === selectedId && !command.disabled);
  const activeIndex = selectedIndex < 0 ? firstEnabledCommandIndex(filtered) : selectedIndex;
  const activeCommand = activeIndex >= 0 ? filtered[activeIndex] : undefined;

  useEffect(() => {
    if (!open) return;
    const activeElement = document.activeElement as HTMLElement | null;
    previousFocusRef.current = activeElement && activeElement !== document.body
      ? activeElement
      : document.querySelector<HTMLElement>('button[title="搜索与操作 Ctrl+K"]');
    setQuery('');
    setSelectedId('');
    const timer = window.setTimeout(() => inputRef.current?.focus(), 0);
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.isComposing) return;
      if (event.key === 'Escape') {
        event.preventDefault();
        onCloseRef.current();
        return;
      }
      if (event.key !== 'Tab' || !dialogRef.current) return;
      const focusable = [...dialogRef.current.querySelectorAll<HTMLElement>('input:not(:disabled), button:not(:disabled):not([tabindex="-1"])')]
        .filter((element) => element.offsetParent !== null);
      if (!focusable.length) return;
      if (event.shiftKey ? document.activeElement === focusable[0] : document.activeElement === focusable.at(-1)) {
        event.preventDefault();
        focusable[event.shiftKey ? focusable.length - 1 : 0].focus();
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener('keydown', onKeyDown);
      const returnTarget = previousFocusRef.current;
      window.requestAnimationFrame(() => {
        if (returnTarget?.isConnected && !document.querySelector('dialog[open]')) returnTarget.focus();
      });
    };
  }, [open]);

  useEffect(() => {
    if (!open || activeIndex < 0) return;
    document.getElementById(`command-option-${activeIndex}`)?.scrollIntoView({block: 'nearest'});
  }, [activeIndex, open, query]);

  function runCommand(index: number) {
    const item = filtered[index];
    if (!item || item.disabled) return;
    previousFocusRef.current?.focus({preventScroll: true});
    onCloseRef.current();
    item.run();
  }

  function onInputKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing || event.keyCode === 229) return;
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const next = nextEnabledCommandIndex(filtered, activeIndex, event.key === 'ArrowDown' ? 1 : -1);
      setSelectedId(filtered[next]?.id ?? '');
      return;
    }
    if (event.key === 'Enter' && activeIndex >= 0) {
      event.preventDefault();
      runCommand(activeIndex);
    }
  }

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center pt-[8vh]" style={{background: 'rgba(0,0,0,.42)'}} onClick={onClose}>
      <div ref={dialogRef} className="workbench-command-dialog w-[min(620px,92vw)] overflow-hidden rounded-xl border" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-modal="true" aria-label="命令面板">
        <div className="flex items-center gap-2 border-b px-3 py-2.5" style={{borderColor: 'var(--line)'}}>
          <Search size={14} style={{color: 'var(--fg-dim)'}} />
          <input ref={inputRef} className="min-w-0 flex-1 border-0 bg-transparent text-[13px]" value={query} onChange={event => {setQuery(event.target.value); setSelectedId('');}} onKeyDown={onInputKeyDown} placeholder="搜索阶段、项目操作或功能…" aria-label="搜索命令" role="combobox" aria-autocomplete="list" aria-controls="command-results" aria-expanded="true" aria-activedescendant={activeCommand ? `command-option-${activeIndex}` : undefined} />
          <button className="icon-btn" type="button" aria-label="关闭命令面板" onClick={onClose}><X size={16} /></button>
        </div>
        <div id="command-results" role="listbox" aria-label="命令结果" className="max-h-[54vh] overflow-auto p-1.5">
          {filtered.length ? filtered.map((item, index) => (
            <button
              key={item.id}
              id={`command-option-${index}`}
              type="button"
              role="option"
              aria-selected={index === activeIndex}
              tabIndex={-1}
              className="flex w-full items-center gap-3 rounded-lg px-2.5 py-2 text-left text-[13px]"
              disabled={item.disabled}
              title={item.reason}
              style={{color: item.disabled ? 'var(--fg-muted)' : 'var(--fg)', background: index === activeIndex ? 'var(--hover-strong)' : 'transparent'}}
              onMouseMove={() => { if (!item.disabled) setSelectedId(item.id); }}
              onClick={() => runCommand(index)}
            >
              <span className="min-w-0 flex-1 wrap-anywhere">{item.label}</span>
              {item.reason ? <span className="max-w-[48%] wrap-anywhere text-[12px]" style={{color: 'var(--fg-muted)'}}>{item.reason}</span> : null}
              {item.shortcut ? <kbd className="rounded border px-1.5 py-0.5 font-mono text-[9px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>{item.shortcut}</kbd> : null}
            </button>
          )) : <div className="p-4 text-center text-[13px]" style={{color: 'var(--fg-muted)'}} role="status">没有匹配的命令</div>}
        </div>
      </div>
    </div>
  );
}
