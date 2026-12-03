import {useEffect, useId, useRef, useState} from 'react';

/** Text drafts commit on blur; cancellation and rejected empty input leave the Timeline intact. */
export function TextContentField({value, onCommit, label = '文本内容', ariaLabel = label, inputClassName = '', showHint = true, maxLength, disabled = false}: {
  value: string; onCommit: (value: string) => void; label?: string; ariaLabel?: string; inputClassName?: string;
  showHint?: boolean; maxLength?: number; disabled?: boolean;
}) {
  const input = useRef<HTMLTextAreaElement>(null), errorId = useId();
  const [error, setError] = useState('');
  useEffect(() => {setError('');}, [value]);
  useEffect(() => {
    const discardOnExit = () => {
      if (!document.fullscreenElement && document.activeElement === input.current && input.current) {
        input.current.value = value; setError('');
      }
    };
    document.addEventListener('fullscreenchange', discardOnExit, true);
    return () => document.removeEventListener('fullscreenchange', discardOnExit, true);
  }, [value]);
  return <label className="inspector-field inspector-field-block"><span>{label}</span>
    <textarea ref={input} data-inspector-input key={value} className={`field ${inputClassName}`.trim()} aria-label={ariaLabel} aria-invalid={Boolean(error)} aria-describedby={error ? errorId : undefined}
      defaultValue={value} rows={4} maxLength={maxLength} disabled={disabled} onBlur={event => {
        const next = event.currentTarget.value;
        if (!next.trim()) {setError(label === '字幕文本' ? '字幕不能为空。删除字幕请使用“删除片段”。' : '文本不能为空。'); event.currentTarget.value = value; return;}
        setError(''); if (next !== value) onCommit(next);
      }} onKeyDown={event => {
        if (event.nativeEvent.isComposing) return;
        if (event.key === 'Escape') {
          event.preventDefault(); event.stopPropagation();
          event.currentTarget.value = value; setError(''); event.currentTarget.blur();
        } else if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
          event.preventDefault(); event.stopPropagation(); event.currentTarget.blur();
        }
      }} />
    {error ? <span id={errorId} className="inspector-field-error" role="alert">{error}</span> : null}
    {showHint ? <span className="inspector-hint">Ctrl+Enter 确认 · Esc 取消</span> : null}
  </label>;
}
