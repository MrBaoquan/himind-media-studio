import {Eye, Sparkles, Undo2, X} from 'lucide-react';
import {useId, useLayoutEffect, useRef, useState, type ReactNode} from 'react';
import {createPortal} from 'react-dom';
import {fixedOverlayPoint} from '../utils/plugin-viewport';
import {creativeChangePlanCanApply, creativeChangePlanImpact, type CreativeChangePlanEnvelope, type CreativeChangeMode} from '../utils/creative-change-plan';

const MODE_COPY: Record<CreativeChangeMode, {label: string; placeholder: string}> = {
  drama: {label: '短剧创作', placeholder: '例如：把第 2 场改得更紧张，并给女主补一个近景'},
  source_cut: {label: '剪辑创作', placeholder: '例如：把第 1 段缩短到 3 秒，并在开头加 0.5 秒淡入'},
  code_animation: {label: '代码动画', placeholder: '例如：把数据卡片改成科技蓝，节奏再快一点'},
  canvas: {label: '画布创作', placeholder: '例如：把选中的三个镜头串成一条快节奏叙事'},
};

export function AiCreationBar({
  mode,
  targetLabel,
  busy = false,
  disabled = false,
  plan = null,
  applied = false,
  error = '',
  placeholder = '',
  leadingControl = null,
  label,
  submitLabel = '生成计划',
  draft,
  inlinePlan = false,
  onPlan,
  onShowPreview,
  onDiscard,
  onUndo,
}: {
  mode: CreativeChangeMode;
  targetLabel: string;
  busy?: boolean;
  disabled?: boolean;
  plan?: CreativeChangePlanEnvelope | null;
  applied?: boolean;
  error?: string;
  placeholder?: string;
  leadingControl?: ReactNode;
  label?: string;
  submitLabel?: string;
  draft?: {value: string; onChange: (value: string) => void};
  inlinePlan?: boolean;
  onPlan: (request: string) => Promise<void> | void;
  onShowPreview?: () => void;
  onDiscard?: () => void;
  onUndo?: () => void;
}) {
  const inputID = useId();
  const copy = MODE_COPY[mode];
  const barRef = useRef<HTMLElement | null>(null);
  const [localRequest, setLocalRequest] = useState('');
  const request = draft?.value ?? localRequest;
  const setRequest = draft?.onChange ?? setLocalRequest;
  const [planPosition, setPlanPosition] = useState<{top: number; left: number; width: number} | null>(null);
  const canSubmit = Boolean(request.trim()) && !busy && !disabled;
  const phase = error ? 'error' : applied ? 'applied' : plan ? 'preview' : busy ? 'planning' : 'idle';

  useLayoutEffect(() => {
    if (!plan || inlinePlan) {
      setPlanPosition(null);
      return;
    }
    const update = () => {
      const rect = barRef.current?.getBoundingClientRect();
      if (!rect) return;
      const width = Math.min(560, window.innerWidth - 16);
      setPlanPosition({
        ...fixedOverlayPoint(rect.left, rect.bottom + 6, width, 0),
        width,
      });
    };
    update();
    window.addEventListener('resize', update);
    window.addEventListener('scroll', update, true);
    return () => {
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', update, true);
    };
  }, [plan, inlinePlan]);

  async function submit() {
    const next = request.trim();
    if (!next || busy || disabled) return;
    await onPlan(next);
  }

  const planCard = plan ? (
        <div className="ai-creation-bar-plan" role="status" data-state={applied ? 'applied' : 'preview'} style={inlinePlan ? {position: 'static', width: '100%'} : planPosition ?? undefined}>
          <div className="ai-creation-bar-plan-copy">
            <strong>{applied ? '已应用，可撤销' : '计划已生成，尚未修改项目'}</strong>
            <span>{plan.intent}</span>
            <em>{creativeChangePlanImpact(plan)}</em>
          </div>
          {plan.missing.length ? <div className="ai-creation-bar-missing">{plan.missing.map((item) => <span key={`${item.label}-${item.why}`}>{item.label} · {item.why}</span>)}</div> : null}
          <div className="ai-creation-bar-actions">
            {onShowPreview && creativeChangePlanCanApply(plan) && !applied ? <button type="button" className="btn" data-ai-plan-preview-trigger onClick={onShowPreview}><Eye size={11} />查看差异</button> : null}
            {applied && onUndo ? <button type="button" className="btn" onClick={onUndo}><Undo2 size={11} />撤销应用</button> : null}
            {onDiscard ? <button type="button" className="btn btn-ghost" aria-label="放弃 AI 计划" onClick={onDiscard}><X size={11} />放弃</button> : null}
          </div>
          <details className="ai-creation-bar-advanced">
            <summary>高级信息</summary>
            <dl>
              <dt>目标</dt><dd>{plan.target.label}</dd>
              <dt>基线</dt><dd>第 {plan.base_revision} 版</dd>
              <dt>适配器</dt><dd>{plan.apply.adapter}</dd>
              <dt>撤销</dt><dd>{plan.undo.strategy}</dd>
              <dt>成本</dt><dd>{plan.cost_basis}</dd>
            </dl>
          </details>
        </div>
  ) : null;

  return (
    <section ref={barRef} className="ai-creation-bar" data-testid="ai-creation-bar" data-mode={mode} data-phase={phase} aria-label={`${copy.label} AI 创作栏`}>
      <div className="ai-creation-bar-main">
        <span className="ai-creation-bar-icon" aria-hidden="true"><Sparkles size={13} /></span>
        {leadingControl}
        <label htmlFor={inputID} className="ai-creation-bar-label">{label || copy.label}</label>
        <input
          id={inputID}
          className="field ai-creation-bar-input"
          value={request}
          onChange={(event) => setRequest(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === 'Enter' && !event.shiftKey) {
              event.preventDefault();
              void submit();
            }
          }}
          placeholder={placeholder || copy.placeholder}
          aria-describedby={`${inputID}-target`}
          disabled={busy || disabled}
        />
        <span id={`${inputID}-target`} className="ai-creation-bar-target" title={targetLabel}>{targetLabel}</span>
        <button type="button" className="btn btn-primary" data-testid="ai-plan-submit" disabled={!canSubmit} onClick={() => void submit()}>
          {busy ? '规划中…' : submitLabel}
        </button>
      </div>

      {error ? <div className="ai-creation-bar-error" role="alert">{error}</div> : null}
      {inlinePlan ? planCard : planCard && planPosition && typeof document !== 'undefined' ? createPortal(planCard, document.body) : null}
    </section>
  );
}
