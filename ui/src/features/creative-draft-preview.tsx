import {Check, Clapperboard, Code2, FileText, Sparkles, Users, X} from 'lucide-react';
import {useEffect, useRef} from 'react';
import type {CreativeChangePlanEnvelope} from '../utils/creative-change-plan';

export type CreativeAIDraftPlan = CreativeChangePlanEnvelope & {
  plan_id: string;
  sections: Record<string, any>;
  warnings?: string[];
};

const SECTION_META: Record<string, {label: string; icon: any}> = {
  brief: {label: '创作需求', icon: FileText},
  story: {label: '故事', icon: Sparkles},
  characters: {label: '角色', icon: Users},
  scenes: {label: '场景', icon: Clapperboard},
  script: {label: '脚本', icon: FileText},
  storyboard: {label: '分镜', icon: Clapperboard},
  production: {label: '代码动画制作', icon: Code2},
};

function array(value: any): any[] { return Array.isArray(value) ? value : []; }
function text(value: any): string { return String(value ?? '').trim(); }

function sectionSummary(section: string, value: any): string {
  const item = value && typeof value === 'object' ? value : {};
  if (section === 'brief') return [text(item.goal), text(item.audience), text(item.duration_seconds) ? `${text(item.duration_seconds)} 秒` : ''].filter(Boolean).join(' · ') || '需求草稿';
  if (section === 'story') return text(item.logline) || text(item.synopsis) || '故事草稿';
  if (section === 'characters') return `${array(item.items).length} 个角色`;
  if (section === 'scenes') return `${array(item.items).length} 个场景`;
  if (section === 'script') return `${array(item.beats).length} 段脚本`;
  if (section === 'storyboard') return `${array(item.shots).length} 个分镜`;
  if (section === 'production') return `${text(item.style_pack) || '模板待选'} · ${text(item.duration_seconds) || '?'} 秒 · ${array(item.data?.items).length} 组数据`;
  return '草稿分区';
}

function SectionBody({section, value}: {section: string; value: any}) {
  const item = value && typeof value === 'object' ? value : {};
  if (section === 'brief') return <dl><dt>目标</dt><dd>{text(item.goal) || '—'}</dd><dt>受众</dt><dd>{text(item.audience) || '—'}</dd><dt>平台</dt><dd>{text(item.platform) || '—'}</dd><dt>时长</dt><dd>{text(item.duration_seconds) ? `${text(item.duration_seconds)} 秒` : '—'}</dd><dt>语气</dt><dd>{text(item.tone) || '—'}</dd></dl>;
  if (section === 'story') return <dl><dt>一句话</dt><dd>{text(item.logline) || '—'}</dd><dt>梗概</dt><dd>{text(item.synopsis) || '—'}</dd><dt>主题</dt><dd>{text(item.theme) || '—'}</dd></dl>;
  if (section === 'characters') return <div className="creative-draft-items">{array(item.items).map((entry: any, index: number) => <div key={entry.id || index}><strong>{text(entry.name) || `角色 ${index + 1}`}</strong><span>{text(entry.role) || '角色'} · {text(entry.appearance) || '外貌待补'}</span></div>)}</div>;
  if (section === 'scenes') return <div className="creative-draft-items">{array(item.items).map((entry: any, index: number) => <div key={entry.id || index}><strong>{text(entry.location) || `场景 ${index + 1}`}</strong><span>{text(entry.time) || '时间待补'} · {text(entry.intent) || '作用待补'}</span></div>)}</div>;
  if (section === 'script') return <div className="creative-draft-items">{array(item.beats).map((entry: any, index: number) => <div key={entry.id || index}><strong>{index + 1}. {text(entry.on_screen_text) || text(entry.narration) || '脚本段'}</strong><span>{text(entry.visual) || '画面待补'} · {text(entry.duration_seconds) || '?'} 秒</span></div>)}</div>;
  if (section === 'storyboard') return <div className="creative-draft-items">{array(item.shots).map((entry: any, index: number) => <div key={entry.id || index}><strong>镜头 {index + 1} · {text(entry.visual) || '画面待补'}</strong><span>{text(entry.prompt) || '生成提示词待补'} · {text(entry.duration_seconds) || '?'} 秒</span></div>)}</div>;
  if (section === 'production') return <CodeProductionBody value={item} />;
  return <pre>{JSON.stringify(value, null, 2)}</pre>;
}

function CodeProductionBody({value}: {value: any}) {
  const item = value && typeof value === 'object' ? value : {};
  const data = item.data && typeof item.data === 'object' ? item.data : {};
  return <div className="creative-code-parameters">
    <dl><dt>模板</dt><dd>{text(item.style_pack) || '—'} @ {text(item.style_version) || '—'}</dd><dt>入口</dt><dd>{text(item.code?.entry) || text(item.entry) || 'render.mjs'}</dd><dt>渲染器</dt><dd>{text(item.renderer) || '—'}</dd><dt>画幅</dt><dd>{text(item.aspect) || '9:16'} · {text(item.duration_seconds) || '?'} 秒</dd><dt>动效</dt><dd>{text(item.animation?.entrance) || 'rise-stagger'} · {text(item.animation?.camera) || 'slow-push'}</dd></dl>
    <div className="creative-draft-items">{array(data.items).map((entry: any, index: number) => <div key={`${entry.name}-${index}`}><strong>{text(entry.name) || `数据 ${index + 1}`}</strong><span>{text(entry.value)} {text(data.unit)}</span></div>)}</div>
    <small>{text(data.source) || '来源待核对'}</small>
  </div>;
}

export function CreativeDraftPreview({plan, busy = false, error = '', onApply, onClose}: {
  plan: CreativeAIDraftPlan;
  busy?: boolean;
  error?: string;
  onApply: () => void | Promise<void>;
  onClose: () => void;
}) {
  const dialogRef = useRef<HTMLElement | null>(null);
  const closeButtonRef = useRef<HTMLButtonElement | null>(null);
  const onCloseRef = useRef(onClose);
  const busyRef = useRef(busy);
  onCloseRef.current = onClose;
  busyRef.current = busy;
  useEffect(() => {
    const previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const focusFrame = window.requestAnimationFrame(() => closeButtonRef.current?.focus());
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        if (!busyRef.current) onCloseRef.current();
        return;
      }
      if (event.key !== 'Tab' || !dialogRef.current) return;
      const focusable = [...dialogRef.current.querySelectorAll<HTMLElement>('button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary, [tabindex]:not([tabindex="-1"])')]
        .filter((element) => element.offsetParent !== null);
      if (!focusable.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener('keydown', onKeyDown);
    return () => {
      window.cancelAnimationFrame(focusFrame);
      document.removeEventListener('keydown', onKeyDown);
      window.requestAnimationFrame(() => {
        const fallback = document.querySelector<HTMLElement>('[data-ai-plan-preview-trigger]');
        const target = previousFocus && previousFocus !== document.body ? previousFocus : fallback;
        if (target?.isConnected) target.focus();
      });
    };
  }, []);
  const sections = Object.entries(plan.sections || {});
  const codePlan = plan.mode === 'code_animation';
  return <div className="creative-draft-preview-backdrop" onClick={() => { if (!busy) onClose(); }}>
    <section ref={dialogRef} className="creative-draft-preview" role="dialog" aria-modal="true" aria-label={codePlan ? 'AI 代码动画计划预览' : 'AI 短剧草稿预览'} onClick={(event) => event.stopPropagation()}>
      <header>
        <div><span>{codePlan ? 'AI 代码动画计划' : 'AI 短剧草稿'}</span><strong>{plan.intent}</strong><small>{plan.target.label} · 基线第 {plan.base_revision} 版</small></div>
        <button ref={closeButtonRef} type="button" className="icon-btn" aria-label="关闭 AI 草稿预览" disabled={busy} onClick={onClose}><X size={14} /></button>
      </header>
      {plan.warnings?.length ? <div className="creative-draft-preview-warnings">{plan.warnings.map((warning) => <span key={warning}>{warning}</span>)}</div> : null}
      <div className="creative-draft-preview-sections">
        {sections.map(([section, value]) => {
          const meta = SECTION_META[section] || {label: section, icon: FileText};
          const Icon = meta.icon;
          return <article key={section} data-section={section}>
            <div className="creative-draft-preview-head"><Icon size={13} /><strong>{meta.label}</strong><span>{sectionSummary(section, value)}</span></div>
            <SectionBody section={section} value={value} />
            <details><summary>查看结构化数据</summary><pre>{JSON.stringify(value, null, 2)}</pre></details>
          </article>;
        })}
      </div>
      {error ? <div className="creative-draft-preview-error" role="alert">{error}</div> : null}
      <footer>
        <span>应用后生成新的创作稿 revision；可从 AI 创作栏撤销。</span>
        <button type="button" className="btn" disabled={busy} onClick={onClose}>稍后再用</button>
        <button type="button" className="btn btn-primary" data-testid="creative-draft-apply" disabled={busy || !sections.length} onClick={() => void onApply()}>{busy ? '应用中…' : <><Check size={12} />应用草稿</>}</button>
      </footer>
    </section>
  </div>;
}
