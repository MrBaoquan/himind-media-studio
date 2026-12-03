import {useEffect, useId, useRef, useState} from 'react';
import {inspectNumberDraft} from './inspector-number-value';

export function NumberField({label, value, onCommit, min, max, step = 0.01, suffix, testId, normalize, ariaLabel, disabled = false}: {
  label: string; value: number; onCommit: (value: number) => void; min?: number; max?: number;
  step?: number; suffix?: string; testId?: string; normalize?: (value: number) => number; ariaLabel?: string; disabled?: boolean;
}) {
  const [error, setError] = useState('');
  const errorId = useId(), input = useRef<HTMLInputElement>(null);
  const current = Number.isFinite(value) ? value : 0;
  useEffect(() => {setError('');}, [current]);
  useEffect(() => {
    // Native Escape may exit fullscreen before a keydown reaches the input.
    // Restore its uncommitted draft before fullscreen focus restoration blurs it.
    const discardOnExit = () => {
      if (!document.fullscreenElement && document.activeElement === input.current && input.current) {
        input.current.value = String(current); setError('');
      }
    };
    document.addEventListener('fullscreenchange', discardOnExit, true);
    return () => document.removeEventListener('fullscreenchange', discardOnExit, true);
  }, [current]);
  return <label className="inspector-field"><span>{label}</span><div className="inspector-number">
    <input ref={input} data-inspector-number data-inspector-input data-testid={testId} aria-label={ariaLabel || label} disabled={disabled} aria-invalid={Boolean(error)} aria-describedby={error ? errorId : undefined}
      className="field" key={String(current)} type="number" defaultValue={current} min={min} max={max} step={step}
      onBlur={event => {
        if (disabled) {event.currentTarget.value = String(current); setError(''); return;}
        const result = inspectNumberDraft(event.currentTarget.value, current, label, min, max);
        setError(result.error);
        if (result.error) event.currentTarget.value = String(current);
        else {
          const next = normalize ? normalize(result.value) : result.value;
          event.currentTarget.value = String(next);
          if (next !== current) onCommit(next);
        }
      }}
      onKeyDown={event => {
        if (event.key === 'Escape') {
          event.preventDefault(); event.stopPropagation();
          event.currentTarget.value = String(current); setError(''); event.currentTarget.blur();
        } else if (event.key === 'Enter') {
          event.preventDefault(); event.stopPropagation(); event.currentTarget.blur();
        }
      }} />
    {suffix ? <em>{suffix}</em> : null}</div>
    {error ? <span id={errorId} className="inspector-field-error" role="alert">{error}</span> : null}
  </label>;
}
