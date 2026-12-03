import {useEffect, useMemo, useRef, useState} from 'react';
import {Command, Search} from 'lucide-react';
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
  const [selectedIndex, setSelectedIndex] = useState(-1);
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
  const activeIndex = filtered[selectedIndex]?.disabled
    ? firstEnabledCommandIndex(filtered)
    : selectedIndex;
  const activeCommand = activeIndex >= 0 ? filtered[activeIndex] : undefined;

  useEffect(() => {
    if (!open) return;
    const activeElement = document.activeElement as HTMLElement | null;
    previousFocusRef.current = activeElement && activeElement !== document.body
      ? activeElement
      : document.querySelector<HTMLElement>('button[title="搜索与操作 Ctrl+K"]');
    setQuery('');
    setSelectedIndex(firstEnabledCommandIndex(commands));
    const timer = window.setTimeout(() => inputRef.current?.focus(), 0);
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onCloseRef.current();
        return;
      }
      if (event.key !== 'Tab' || !dialogRef.current) return;
      const focusable = [...dialogRef.current.querySelectorAll<HTMLElement>('input:not(:disabled), button:not(:disabled), [tabindex]:not([tabindex="-1"])')]
        .filter((element) => element.offsetParent !== null);
      if (!focusable.length) return;
      event.preventDefault();
      focusable[event.shiftKey ? focusable.length - 1 : 0].focus();
    };
    document.addEventListener('keydown', onKeyDown);
    return () => {
      window.clearTimeout(timer);
      document.removeEventListener('keydown', onKeyDown);
      const returnTarget = previousFocusRef.current;
      window.requestAnimationFrame(() => {
        if (returnTarget?.isConnected) returnTarget.focus();
      });
    };
  }, [commands, open]);

  useEffect(() => {
    if (!open) return;
    setSelectedIndex(firstEnabledCommandIndex(filtered));
  }, [filtered, open]);

  useEffect(() => {
    if (!open || activeIndex < 0) return;
    document.getElementById(`command-option-${activeIndex}`)?.scrollIntoView({block: 'nearest'});
  }, [activeIndex, open]);

  function runCommand(index: number) {
    const item = filtered[index];
    if (!item || item.disabled) return;
    item.run();
    onCloseRef.current();
  }

  function onInputKeyDown(event: React.KeyboardEvent<HTMLInputElement>) {
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      setSelectedIndex((current) => nextEnabledCommandIndex(filtered, current, event.key === 'ArrowDown' ? 1 : -1));
      return;
    }
    if (event.key === 'Enter' && activeIndex >= 0) {
      event.preventDefault();
      runCommand(activeIndex);
    }
  }

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-start justify-center pt-[12vh]" style={{background: 'rgba(0,0,0,.42)'}} onClick={onClose}>
      <div ref={dialogRef} className="w-[min(620px,92vw)] overflow-hidden rounded-xl border" style={{background: 'var(--ink-900)', borderColor: 'var(--line-strong)', boxShadow: 'var(--shadow)'}} onClick={(event) => event.stopPropagation()} role="dialog" aria-modal="true" aria-label="命令面板">
        <div className="flex items-center gap-2 border-b px-3 py-2.5" style={{borderColor: 'var(--line)'}}>
          <Search size={14} style={{color: 'var(--fg-dim)'}} />
          <input ref={inputRef} className="min-w-0 flex-1 border-0 bg-transparent text-[12.5px] outline-none" value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={onInputKeyDown} placeholder="搜索阶段、项目操作或功能…" aria-label="搜索命令" role="combobox" aria-autocomplete="list" aria-controls="command-results" aria-expanded="true" aria-activedescendant={activeCommand ? `command-option-${activeIndex}` : undefined} />
          <span className="badge"><Command size={9} /> K</span>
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
              className="flex w-full items-center gap-3 rounded-lg px-2.5 py-2 text-left text-[11.5px]"
              disabled={item.disabled}
              title={item.reason}
              style={{opacity: item.disabled ? 0.45 : 1, background: index === activeIndex ? 'var(--hover-strong)' : 'transparent'}}
              onMouseEnter={() => { if (!item.disabled) setSelectedIndex(index); }}
              onClick={() => runCommand(index)}
            >
              <span className="min-w-0 flex-1 truncate">{item.label}</span>
              {item.reason ? <span className="max-w-[210px] truncate text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{item.reason}</span> : null}
              {item.shortcut ? <kbd className="rounded border px-1.5 py-0.5 font-mono text-[9px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>{item.shortcut}</kbd> : null}
            </button>
          )) : <div className="p-4 text-center text-[11px]" style={{color: 'var(--fg-dim)'}} role="status">没有匹配的命令</div>}
        </div>
      </div>
    </div>
  );
}
