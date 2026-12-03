import {useState} from 'react';
import type {ReactNode} from 'react';
import {copyDiagnostic, friendlyError} from '../utils/userFacing';

export const cx = (...parts: Array<string | false | null | undefined>) =>
  parts.filter(Boolean).join(' ');

export function Badge({
  children,
  tone,
}: {
  children: ReactNode;
  tone?: 'accent' | 'ok' | 'warn' | 'err';
}) {
  return <span className={cx('badge', tone && `badge-${tone}`)}>{children}</span>;
}

export function SectionLabel({children, trailing}: {children: ReactNode; trailing?: ReactNode}) {
  return (
    <div className="section-label">
      <span>{children}</span>
      {trailing ? <span className="normal-case tracking-normal">{trailing}</span> : null}
    </div>
  );
}

export function Kv({label, value}: {label: string; value: ReactNode}) {
  return (
    <div className="kv">
      <dt>{label}</dt>
      <dd>{value}</dd>
    </div>
  );
}

export function Empty({title, hint}: {title: string; hint?: string}) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-1 px-6 text-center">
      <div className="text-[12.5px]" style={{color: 'var(--fg-muted)'}}>{title}</div>
      {hint ? <div className="text-[11.5px]" style={{color: 'var(--fg-dim)'}}>{hint}</div> : null}
    </div>
  );
}
export function UserError({
  error,
  context,
  onRetry,
  retryLabel = '重试',
  compact = false,
}: {
  error?: string | null;
  context: string;
  onRetry?: () => void;
  retryLabel?: string;
  compact?: boolean;
}) {
  const [notice, setNotice] = useState('');
  if (!error) return null;
  return (
    <div
      role="alert"
      className={compact ? 'max-w-[420px] rounded-lg px-2.5 py-2 text-left' : 'w-full rounded-lg px-3 py-2.5 text-left'}
      style={{border: '1px solid var(--err-soft)', background: 'var(--err-soft)', color: 'var(--fg)'}}
    >
      <div className={compact ? 'text-[10.5px] leading-4' : 'text-[12px] leading-5'}>{friendlyError(error)}</div>
      <div className="mt-1.5 flex flex-wrap items-center gap-1.5">
        {onRetry ? <button type="button" className="btn h-6" onClick={onRetry}>{retryLabel}</button> : null}
        <button
          type="button"
          className="btn btn-ghost h-6"
          onClick={() => {
            void copyDiagnostic(context, error).then((ok) => setNotice(ok ? '诊断信息已复制' : '复制失败，请稍后重试'));
          }}
        >
          复制诊断
        </button>
        {notice ? <span className="text-[9.5px]" style={{color: 'var(--fg-dim)'}}>{notice}</span> : null}
      </div>
    </div>
  );
}
