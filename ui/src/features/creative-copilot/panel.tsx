import {useEffect, useId, useRef, useState, type CSSProperties, type UIEvent} from 'react';
import {createPortal} from 'react-dom';
import {AlertTriangle, ArrowUpRight, CheckCircle2, ListChecks, Loader2, Pin, PinOff, RefreshCw, RotateCcw, Send, Sparkles, Square, Trash2, X} from 'lucide-react';
import {callCapability} from '../../api/capability';
import {
  contextChangeSummary,
  contextChoice,
  contextTransition,
  copilotSessionKey,
  copilotSelectionLabel,
  copilotStageLabel,
  createCopilotTarget,
  normalizeConversationId,
  pinCopilotTarget,
  resolveCopilotLayout,
  type CopilotContextSnapshot,
  type CopilotContextTransition,
  type CopilotPinnedTarget,
  type CopilotSelection,
  type CopilotTarget,
} from './model';
import './panel.css';

type ResolvedContext = {target: CopilotTarget; label: string; proposal_schema: string};
type TurnReceipt = {requestId: string; proposalSchema: string; target: CopilotTarget};
type TurnResult = {
  state: string;
  text?: string;
  proposal?: {schema: string; text: string};
  questions?: Array<{id?: string; text?: string; header?: string}>;
};
type RestoreItem = {
  requestId?: string;
  request?: string;
  message?: string;
  state?: string;
  target?: CopilotTarget;
  proposalSchema?: string;
  result?: TurnResult;
};
type RestorePage = {items?: RestoreItem[]; next_cursor?: number | null; paused_reason?: string | null};
type Session = {
  id: string;
  resolve(target: CopilotTarget): Promise<ResolvedContext>;
  send(input: {requestId: string; target: CopilotTarget; message: string}): Promise<{state?: string; runtime_provider?: string}>;
  observe?(turn: {requestId: string; proposalSchema: string; target: CopilotTarget}, options: {signal: AbortSignal; onStatus(result: TurnResult): void}): Promise<TurnResult>;
  stop?(requestId: string): Promise<unknown>;
  restore?(options: {after?: number}): Promise<RestorePage>;
  reconcile?(requestId: string): Promise<TurnResult>;
  resume?(): Promise<unknown>;
};
type SDK = {
  create(options: {workspace: string; conversationId?: string}): Session;
  observationError?(error: unknown): boolean;
};

type TurnView = {
  requestId: string;
  prompt: string;
  state: string;
  target?: CopilotTarget;
  proposalSchema?: string;
  reply?: string;
  proposal?: {schema: string; text: string};
  proposalState?: 'ready' | 'staged' | 'dismissed';
  questions?: Array<{id?: string; text?: string; header?: string}>;
  error?: string;
};

type CopilotPlan = {
  schema?: string;
  plan_id: string;
  kind: string;
  status: string;
  title?: string;
  summary?: string;
  request?: string;
  source_text?: string;
  stage?: string;
  project_id?: string;
  blockers?: string[];
  warnings?: string[];
  timeline_plan?: {commands?: unknown[]; formatted?: string; target_index?: number};
  applied_revision?: number;
  undone_revision?: number;
  base_creative_revision?: number;
  base_project_revision?: number;
  base_timeline_revision?: number;
  section?: string;
  impact?: Array<{kind?: string; summary?: string}>;
  render_plan?: {project_id?: string; timeline_revision?: number; duration_frames?: number; has_clips?: boolean; track_count?: number};
  job_id?: string;
  job_status?: string;
  review_status?: string;
  review_blockers?: string[];
  created_at?: string;
  updated_at?: string;
};

type CopilotJob = {
  job_id: string;
  project_id?: string;
  status: string;
  progress?: number;
  stage?: string;
  adapter?: string;
  artifact_id?: string;
  message?: string;
  created_at?: string;
  updated_at?: string;
};

type PlanAction = 'apply' | 'undo' | 'reject';
type PendingConfirmation = {kind: 'plan'; planId: string; action: PlanAction} | {kind: 'job'; jobId: string; action: 'cancel'};
type PlanListResult = {state?: string; plans?: CopilotPlan[]; jobs?: CopilotJob[]};
type PlanActionResult = {state?: string; plan?: CopilotPlan; blockers?: string[]; creative?: {revision?: number}; timeline?: {revision?: number}};

export function creativeCopilotSDK(): SDK | undefined {
  return (window as Window & {HiMindConversation?: SDK}).HiMindConversation;
}

function errorText(error: unknown) {
  const message = error instanceof Error ? error.message : String(error);
  if (message.includes('CONTEXT_STALE')) return '当前创作稿或选区已经变化，请重新核对上下文。';
  if (/MODEL_ROUTE|AUTH_REQUIRED/.test(message)) return '无法连接模型，请在 Agent 的 AI 连接中检查。';
  if (message.includes('CONTEXT_TOO_LARGE')) return '本轮上下文超过宿主上限，请缩小选区。';
  if (message.includes('capability broker body too large')) return '创作上下文超过宿主请求上限，请缩小选区后重试。';
  return message;
}

type ProposalLike = {schema?: string; text?: string};

function proposalText(value: ProposalLike | string | undefined): string {
  let text = typeof value === 'string' ? value : String(value?.text || '');
  for (let depth = 0; depth < 3 && text.trim().startsWith('{'); depth += 1) {
    try {
      const parsed = JSON.parse(text) as {schema?: unknown; text?: unknown; proposal?: {schema?: unknown; text?: unknown}};
      const nested = parsed.proposal && typeof parsed.proposal.text === 'string' ? parsed.proposal : parsed;
      if (typeof nested.text !== 'string') break;
      text = nested.text;
    } catch {
      break;
    }
  }
  return text.trim();
}

function normalizeProposal(value: ProposalLike | undefined): {schema: string; text: string} | undefined {
  if (!value) return undefined;
  const text = proposalText(value);
  if (!text) return undefined;
  return {schema: value.schema || '', text};
}

function restoredTurn(item: RestoreItem): TurnView | null {
  const requestId = String(item.requestId || item.request || '').trim();
  if (!requestId) return null;
  const result = item.result;
  const proposal = normalizeProposal(result?.proposal);
  const text = proposalText(result?.text);
  return {
    requestId,
    prompt: String(item.message || ''),
    state: String(result?.state || item.state || 'unknown'),
    target: item.target,
    proposalSchema: String(item.proposalSchema || proposal?.schema || ''),
    reply: proposal?.text || text,
    proposal,
    questions: result?.questions,
  };
}

function mergeTurns(current: TurnView[], incoming: TurnView[]) {
  const rows = new Map(current.map((turn) => [turn.requestId, turn]));
  for (const turn of incoming) rows.set(turn.requestId, {...rows.get(turn.requestId), ...turn});
  return [...rows.values()];
}

export function CreativeCopilot({
  workspace,
  drafts,
  open,
  onOpenChange,
  context,
  stage,
  hasAttention = false,
  topOffset = 96,
  showLauncher = false,
  prefill,
  onPrefillHandled,
  onOpenCreative,
  onDomainChanged,
}: {
  workspace: string;
  drafts?: Map<string, string>;
  open: boolean;
  onOpenChange(open: boolean): void;
  context: CopilotContextSnapshot | null;
  stage: CopilotContextSnapshot['stage'];
  hasAttention?: boolean;
  topOffset?: number;
  showLauncher?: boolean;
  prefill?: {id: number; text: string} | null;
  onPrefillHandled?(id: number): void;
  onOpenCreative?(): void;
  onDomainChanged?(): Promise<void> | void;
}) {
  const titleId = useId();
  const inputId = useId();
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const panelRef = useRef<HTMLElement>(null);
  const logRef = useRef<HTMLDivElement>(null);
  const stickToLogBottom = useRef(true);
  const previousFocus = useRef<HTMLElement | null>(null);
  const session = useRef<Session | null>(null);
  const sessionCreativeId = useRef('');
  const appliedPrefill = useRef(0);
  const observer = useRef<AbortController | null>(null);
  const lastContext = useRef<CopilotContextSnapshot | null>(null);
  const [viewportWidth, setViewportWidth] = useState(() => window.innerWidth);
  const draftKey = context ? copilotSessionKey(workspace, context.creative.id) : '';
  const [draft, updateDraft] = useState(() => drafts?.get(draftKey) ?? '');
  const [sending, setSending] = useState(false);
  const mounted = useRef(true);
  function setDraft(value: string) {
    if (!mounted.current) return;
    if (draftKey && drafts) {
      if (value) drafts.set(draftKey, value);
      else drafts.delete(draftKey);
    }
    updateDraft(value);
  }
  const [turns, setTurns] = useState<TurnView[]>([]);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [restoring, setRestoring] = useState(false);
  const [watching, setWatching] = useState(false);
  const [activeRequest, setActiveRequest] = useState('');
  const [transition, setTransition] = useState<{kind: CopilotContextTransition['kind']; previous: CopilotContextSnapshot; next: CopilotContextSnapshot} | null>(null);
  const [pinned, setPinned] = useState<CopilotPinnedTarget | null>(null);
  const [plans, setPlans] = useState<CopilotPlan[]>([]);
  const [jobs, setJobs] = useState<CopilotJob[]>([]);
  const [plansLoading, setPlansLoading] = useState(false);
  const [planError, setPlanError] = useState('');
  const [busyCard, setBusyCard] = useState('');
  const [pendingConfirmation, setPendingConfirmation] = useState<PendingConfirmation | null>(null);
  const [approvedContext, setApprovedContext] = useState<CopilotContextSnapshot | null>(context);
  const layout = resolveCopilotLayout({viewportWidth, stage, userOpen: open, hasAttention});
  const sdk = creativeCopilotSDK();

  async function refreshPlanCards(announce = false) {
    if (!context) return;
    setPlansLoading(true);
    setPlanError('');
    try {
      const payload = await callCapability<PlanListResult>('media.workbench.copilot.plan.list', {
        workspace_root: workspace,
        creative_id: context.creative.id,
      });
      setPlans(Array.isArray(payload.plans) ? payload.plans : []);
      setJobs(Array.isArray(payload.jobs) ? payload.jobs : []);
      if (announce) setStatus('已刷新计划与后台任务。');
    } catch (cause) {
      setPlanError(errorText(cause));
    } finally {
      setPlansLoading(false);
    }
  }

  useEffect(() => {
    const sync = () => setViewportWidth(window.innerWidth);
    window.addEventListener('resize', sync);
    return () => window.removeEventListener('resize', sync);
  }, []);

  useEffect(() => {
    if (!open) return;
    previousFocus.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const timer = window.setTimeout(() => {
      const input = inputRef.current;
      (input && !input.disabled ? input : panelRef.current?.querySelector('button'))?.focus();
    }, 0);
    const escape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.isComposing || event.defaultPrevented) return;
      if (document.querySelector('[aria-modal="true"]:not(.creative-copilot)')) return;
      event.preventDefault();
      onOpenChange(false);
    };
    window.addEventListener('keydown', escape, true);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener('keydown', escape, true);
      const trigger = previousFocus.current;
      requestAnimationFrame(() => {
        if (document.activeElement !== document.body || document.querySelector('[aria-modal="true"]')) return;
        if (trigger?.isConnected && trigger !== document.body) trigger.focus();
        else document.querySelector<HTMLElement>('[aria-label="打开创作副驾"]')?.focus();
      });
    };
  }, [open, onOpenChange]);

  useEffect(() => {
    if (!open || layout.mode === 'docked') return;
    const root = document.getElementById('root');
    const wasInert = root?.inert;
    if (root) root.inert = true;
    const trapFocus = (event: KeyboardEvent) => {
      if (event.key !== 'Tab' || !panelRef.current) return;
      const focusable = Array.from(panelRef.current.querySelectorAll<HTMLElement>(
        'button:not([disabled]), textarea:not([disabled]), input:not([disabled]), select:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])',
      )).filter((element) => element.getClientRects().length > 0);
      if (!focusable.length) return;
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (!panelRef.current.contains(document.activeElement)) {
        event.preventDefault();
        (event.shiftKey ? last : first).focus();
      } else if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };
    document.addEventListener('keydown', trapFocus, true);
    return () => {
      document.removeEventListener('keydown', trapFocus, true);
      if (root) root.inert = Boolean(wasInert);
    };
  }, [open, layout.mode]);

  useEffect(() => {
    if (!open || !stickToLogBottom.current) return;
    const log = logRef.current;
    if (log) log.scrollTop = log.scrollHeight;
  }, [open, turns]);

  useEffect(() => {
    if (!open || !prefill || appliedPrefill.current === prefill.id) return;
    appliedPrefill.current = prefill.id;
    const next = draft.trim() ? draft + '\n' + prefill.text : prefill.text;
    if (next.length > 8000) {
      setError('加入说明后将超过 8000 字。原有输入已保留，请缩短后再试。');
      onPrefillHandled?.(prefill.id);
      return;
    }
    setDraft(next);
    setError('');
    setStatus('已带入创作说明，可直接发送或继续补充。');
    window.setTimeout(() => {
      const input = inputRef.current;
      if (!input) return;
      input.focus();
      input.setSelectionRange(next.length, next.length);
    }, 0);
    onPrefillHandled?.(prefill.id);
  }, [open, prefill, onPrefillHandled]);

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; observer.current?.abort(); };
  }, []);

  useEffect(() => {
    if (!open || !context) return;
    void refreshPlanCards();
  }, [context?.creative.id, open, workspace]);

  useEffect(() => {
    if (!context) {
      lastContext.current = null;
      setApprovedContext(null);
      setTransition(null);
      setPinned(null);
      setPlans([]);
      setJobs([]);
      setPlanError('');
      setPendingConfirmation(null);
      return;
    }
    const previous = lastContext.current;
    lastContext.current = context;
    if (!previous) {
      setApprovedContext(context);
      setTransition(null);
      return;
    }
    const result = contextTransition(previous, context, pinned);
    if (result.kind === 'same') {
      setApprovedContext(context);
      setTransition(null);
      return;
    }
    if (result.kind === 'session_switch') {
      observer.current?.abort();
      observer.current = null;
      session.current = null;
      sessionCreativeId.current = '';
      setTurns([]);
      setPinned(null);
      setApprovedContext(context);
      setTransition(null);
      setPlans([]);
      setJobs([]);
      setPlanError('');
      setPendingConfirmation(null);
      setStatus('已切换到另一创作稿，正在恢复该稿会话…');
      return;
    }
    setTransition({kind: result.kind, previous, next: context});
    if (result.kind === 'blocked') setApprovedContext(null);
  }, [context, pinned]);

  useEffect(() => {
    if (!context || !sdk?.create || !open) return;
    if (session.current && sessionCreativeId.current === context.creative.id) return;
    const key = copilotSessionKey(workspace, context.creative.id);
    let conversationId: string | undefined;
    try { conversationId = normalizeConversationId(localStorage.getItem(key)); } catch {}
    const client = sdk.create({workspace, conversationId});
    session.current = client;
    sessionCreativeId.current = context.creative.id;
    try { localStorage.setItem(key, client.id); } catch {}
    setRestoring(true);
    setError('');
    setStatus('正在恢复创作稿会话…');
    void (async () => {
      try {
        if (!client.restore) return;
        let after: number | undefined;
        const restored: TurnView[] = [];
        do {
          const page = await client.restore({after});
          for (const item of page.items || []) {
            const turn = restoredTurn(item);
            if (turn) restored.push(turn);
          }
          after = page.next_cursor ?? undefined;
        } while (after != null);
        setTurns((current) => mergeTurns(current, restored));
        setStatus(restored.length ? `已恢复 ${restored.length} 轮对话。` : '已连接创作稿会话。');
      } catch (cause) {
        setError(errorText(cause));
      } finally {
        setRestoring(false);
      }
    })();
  }, [context?.creative.id, open, sdk, workspace]);

  function chooseContext(choice: 'use_current' | 'pin_previous' | 'keep_pinned' | 'clear_pin') {
    if (!transition) return;
    const result = contextChoice(
      transition.kind === 'pinned'
        ? {kind: 'pinned', pinnedTarget: pinned!, nextTarget: createCopilotTarget(transition.next)}
        : {kind: 'changed', previousTarget: createCopilotTarget(transition.previous), nextTarget: createCopilotTarget(transition.next)},
      choice,
      transition.previous,
    );
    if (result.action === 'blocked') {
      setError(result.reason || '当前上下文不可发送。');
      return;
    }
    if (result.action === 'send_current') {
      setApprovedContext(transition.next);
      setPinned(null);
      setTransition(null);
      return;
    }
    if (result.action === 'send_pinned') {
      setPinned(result.pinned || pinned);
      setApprovedContext(transition.previous);
      setTransition(null);
    }
  }

  function clearPin() {
    setPinned(null);
    if (context) setApprovedContext(context);
    setTransition(null);
    setStatus('已解除固定，后续发送使用当前上下文。');
  }

  function handleLogScroll(event: UIEvent<HTMLDivElement>) {
    const element = event.currentTarget;
    stickToLogBottom.current = element.scrollHeight - element.scrollTop - element.clientHeight < 96;
  }

  function revealPlan(planId: string) {
    stickToLogBottom.current = false;
    window.setTimeout(() => {
      const plan = Array.from(logRef.current?.querySelectorAll<HTMLElement>('[data-plan-id]') || [])
        .find((element) => element.dataset.planId === planId);
      plan?.scrollIntoView({block: 'start', behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth'});
    }, 0);
  }

  function upsertPlan(plan: CopilotPlan) {
    setPlans((current) => {
      const next = current.filter((item) => item.plan_id !== plan.plan_id);
      next.push(plan);
      return next.sort((a, b) => String(b.updated_at || b.created_at || '').localeCompare(String(a.updated_at || a.created_at || '')));
    });
  }

  function upsertJob(job: CopilotJob) {
    setJobs((current) => {
      const next = current.filter((item) => item.job_id !== job.job_id);
      next.push(job);
      return next.sort((a, b) => String(b.updated_at || '').localeCompare(String(a.updated_at || '')));
    });
  }

  async function stageProposal(turn: TurnView) {
    if (!turn.proposal || !turn.target || !context) {
      setError('提案缺少可核对的目标版本，请重新发起本轮对话。');
      return;
    }
    const key = `stage:${turn.requestId}`;
    setBusyCard(key);
    setError('');
    setStatus('正在校验提案版本并保存计划…');
    try {
      const payload = await callCapability<PlanActionResult>('media.workbench.conversation.proposal.stage', {
        workspace_root: workspace,
        target: turn.target,
        schema: turn.proposal.schema || turn.proposalSchema,
        text: turn.proposal.text,
        request: turn.requestId,
      });
      if (payload.plan) {
        upsertPlan(payload.plan);
        revealPlan(payload.plan.plan_id);
      }
      setTurns((current) => current.map((item) => item.requestId === turn.requestId ? {...item, proposalState: 'staged'} : item));
      setStatus(payload.plan?.status === 'pending_confirmation'
        ? '提案已保存为动作计划；请审阅后手动确认执行。'
        : '提案已保存为可恢复计划；当前阶段仅支持审阅。');
    } catch (cause) {
      setError(errorText(cause));
    } finally {
      setBusyCard('');
    }
  }

  async function executePlanAction(plan: CopilotPlan, action: PlanAction) {
    const creativeId = context?.creative.id || '';
    if (!creativeId) return;
    const key = `plan:${plan.plan_id}:${action}`;
    setBusyCard(key);
    setError('');
    setPendingConfirmation(null);
    setStatus(action === 'apply' ? '正在应用已确认计划…' : action === 'undo' ? '正在撤销计划…' : '正在拒绝计划…');
    try {
      const payload = await callCapability<PlanActionResult>(`media.workbench.copilot.plan.${action}`, {
        workspace_root: workspace,
        creative_id: creativeId,
        plan_id: plan.plan_id,
        ...(action === 'apply' ? {confirmed: true} : {}),
      });
      if (payload.plan) upsertPlan(payload.plan);
      if (payload.state === 'applied' || payload.state === 'undone') await onDomainChanged?.();
      if (payload.state === 'applied') {
        setStatus(`计划已应用${payload.creative?.revision ? `，创作稿更新到第 ${payload.creative.revision} 版` : payload.timeline?.revision ? `，时间线更新到第 ${payload.timeline.revision} 版` : ''}。`);
      } else if (payload.state === 'undone') {
        setStatus('计划已撤销，恢复版本已保留。');
      } else if (payload.state === 'rejected') {
        setStatus('计划已拒绝，不会执行。');
      } else if (payload.state === 'stale') {
        setStatus(`计划已过期：${(payload.blockers || plan.blockers || []).map(cardBlockerLabel).join('；') || '上下文版本已经变化'}。`);
      } else if (payload.state === 'blocked') {
        setStatus(`计划未执行：${(payload.blockers || plan.blockers || []).map(cardBlockerLabel).join('；') || '仍有待处理条件'}。`);
      }
      if (!payload.plan) await refreshPlanCards();
    } catch (cause) {
      setError(errorText(cause));
      await refreshPlanCards();
    } finally {
      setBusyCard('');
    }
  }

  function requestPlanAction(plan: CopilotPlan, action: PlanAction) {
    if (action === 'reject') {
      void executePlanAction(plan, action);
      return;
    }
    setPendingConfirmation({kind: 'plan', planId: plan.plan_id, action});
  }

  async function refreshJobCard(job: CopilotJob) {
    const key = `job:${job.job_id}:refresh`;
    setBusyCard(key);
    setError('');
    try {
      if (job.stage === 'render') {
        const payload = await callCapability<{job?: CopilotJob}>('media.workbench.render.status', {
          workspace_root: workspace,
          job_id: job.job_id,
        });
        if (payload.job) upsertJob({...job, ...payload.job});
        setStatus(`已刷新导出任务 ${job.job_id}。`);
      } else {
        await refreshPlanCards(true);
      }
    } catch (cause) {
      setError(errorText(cause));
    } finally {
      setBusyCard('');
    }
  }

  async function cancelJobCard(job: CopilotJob) {
    const key = `job:${job.job_id}:cancel`;
    setBusyCard(key);
    setError('');
    setPendingConfirmation(null);
    setStatus('正在请求取消后台任务…');
    try {
      const payload = await callCapability<{job?: CopilotJob; message?: string; cancel_requested?: boolean}>('media.workbench.render.cancel', {
        workspace_root: workspace,
        job_id: job.job_id,
      });
      if (payload.job) upsertJob({...job, ...payload.job});
      setStatus(payload.message || (payload.cancel_requested ? '已请求取消，等待后台确认。' : '任务已取消。'));
    } catch (cause) {
      setError(errorText(cause));
    } finally {
      setBusyCard('');
    }
  }

  function requestJobCancel(job: CopilotJob) {
    setPendingConfirmation({kind: 'job', jobId: job.job_id, action: 'cancel'});
  }

  async function startWatch(active: TurnReceipt) {
    if (!session.current?.observe || observer.current) return;
    const controller = new AbortController();
    observer.current = controller;
    setWatching(true);
    setActiveRequest(active.requestId);
    setError('');
    try {
      const result = await session.current.observe(active, {
        signal: controller.signal,
        onStatus: (item) => setStatus(item.state === 'running' ? '副驾正在处理当前上下文…'
          : item.state === 'stopping' ? '正在等待停止回执…' : '正在核对本轮状态…'),
      });
      setTurns((current) => current.map((turn) => {
        if (turn.requestId !== active.requestId) return turn;
        const proposal = normalizeProposal(result.proposal) || turn.proposal;
        return {
          ...turn,
          state: result.state,
          reply: proposal?.text || proposalText(result.text) || turn.reply,
          proposal,
          target: active.target,
          proposalSchema: active.proposalSchema,
          questions: result.questions || turn.questions,
        };
      }));
      setStatus(result.state === 'completed' ? '本轮已完成。' : result.state === 'canceled' ? '本轮已停止。' : '本轮状态需要核对。');
    } catch (cause) {
      if (!controller.signal.aborted) {
        const message = errorText(cause);
        setStatus('本轮处理失败，请查看会话中的错误。');
        setTurns((current) => current.map((turn) => turn.requestId === active.requestId ? {...turn, state: 'failed', error: message} : turn));
      }
    } finally {
      observer.current = null;
      setWatching(false);
      setActiveRequest('');
    }
  }

  async function send() {
    const message = draft.trim();
    if (!message || !context || !session.current || watching || restoring || sending) return;
    if (transition?.kind === 'changed' || transition?.kind === 'blocked' || !approvedContext) {
      setError('上下文已经变化，请先选择使用新上下文或固定旧目标。');
      return;
    }
    const sendContext = pinned ? transition?.previous || approvedContext || context : approvedContext || context;
    const target = pinned?.target || createCopilotTarget(sendContext);
    // The backend can reverse-link a creative to a project/timeline that the current project detail has not loaded yet.
    // Resolve the canonical backend version for the current target; pinned targets keep their exact version.
    const resolveTarget = pinned ? target : {...target, version: ''};
    const requestId = crypto.randomUUID();
    setError('');
    setSending(true);
    stickToLogBottom.current = true;
    setStatus(pinned ? '正在使用固定目标投递…' : '正在投递到当前创作上下文…');
    setTurns((current) => [...current, {requestId, prompt: message, state: 'sending'}]);
    try {
      const canonical = pinned ? {target} : await callCapability<ResolvedContext>('media.workbench.conversation.context', {
        workspace_root: workspace,
        target: resolveTarget,
      });
      const canonicalTarget = canonical.target;
      if (!canonicalTarget?.version || canonicalTarget.kind !== resolveTarget.kind || canonicalTarget.id !== resolveTarget.id) {
        throw new Error('PLUGIN_CONVERSATION_CONTEXT_INVALID');
      }
      if (!mounted.current) return;
      const resolved = await session.current.resolve(canonicalTarget);
      if (!mounted.current) return;
      setTurns((current) => current.map((turn) => turn.requestId === requestId ? {
        ...turn,
        target: resolved.target,
        proposalSchema: resolved.proposal_schema,
      } : turn));
      let receipt: {state?: string};
      try {
        receipt = await session.current.send({requestId, target: resolved.target, message});
      } catch (cause) {
        if (!sdk?.observationError?.(cause)) throw cause;
        receipt = {state: 'delivery_unknown'};
      }
      if (!mounted.current) return;
      if (drafts?.get(draftKey) === draft || !drafts) setDraft('');
      setTurns((current) => current.map((turn) => turn.requestId === requestId ? {...turn, state: receipt.state || 'queued'} : turn));
      const active = {requestId, proposalSchema: resolved.proposal_schema, target: resolved.target};
      if (receipt.state === 'delivery_unknown' || !session.current.observe) {
        setStatus('投递状态待确认，可重新打开副驾核对原请求。');
        return;
      }
      void startWatch(active);
    } catch (cause) {
      const messageText = errorText(cause);
      setStatus('发送失败，请查看会话中的错误。');
      setTurns((current) => current.map((turn) => turn.requestId === requestId ? {...turn, state: 'failed', error: messageText} : turn));
    } finally {
      setSending(false);
    }
  }

  async function stop() {
    if (!session.current?.stop || !activeRequest) return;
    try {
      await session.current.stop(activeRequest);
      setStatus('正在等待停止回执…');
    } catch (cause) {
      setError(errorText(cause));
    }
  }

  const panel = (
    <section
      ref={panelRef}
      className="creative-copilot"
      style={{'--copilot-top-offset': topOffset + 'px'} as CSSProperties}
      data-mode={layout.mode}
      data-open={open}
      role="dialog"
      aria-modal={open && layout.mode !== 'docked' ? true : undefined}
      aria-labelledby={titleId}
      aria-busy={watching || restoring || sending}
    >
      <header className="creative-copilot-head">
        <div className="creative-copilot-title">
          <Sparkles size={15} aria-hidden="true" />
          <div><h2 id={titleId}>创作副驾</h2><p>同一创作稿，贯穿全部阶段</p></div>
        </div>
        <button type="button" className="icon-btn" aria-label="关闭创作副驾" onClick={() => onOpenChange(false)}><X size={15} /></button>
      </header>

      {!context ? (
        <div className="creative-copilot-empty">
          <strong>先选择一个创作稿</strong>
          <p>副驾会绑定到该创作稿，并在需求、创意、分镜、剪辑、审片和导出之间保留同一条会话。</p>
          {onOpenCreative ? <button type="button" className="btn btn-primary" onClick={onOpenCreative}><ArrowUpRight size={13} />打开创作稿</button> : null}
        </div>
      ) : (
        <>
          <div className="creative-copilot-context" aria-label="当前副驾上下文">
            <div className="creative-copilot-context-primary">
              <span className="creative-copilot-stage-badge">{copilotStageLabel(context.stage)}</span>
              <strong title={context.creative.title}>{context.creative.title}</strong>
              <small>第 {context.creative.revision} 版</small>
            </div>
            <div className="creative-copilot-context-selection">
              <span>选区</span>
              <strong title={copilotSelectionLabel(context.selection)}>{copilotSelectionLabel(context.selection)}</strong>
            </div>
            {context.project || context.timeline ? <div className="creative-copilot-context-refs">
              {context.project ? <span title={`${context.project.name} · 第 ${context.project.revision} 版`}>项目 · {context.project.name} · r{context.project.revision}</span> : null}
              {context.timeline ? <span>时间线 · r{context.timeline.revision}{context.timeline.hasClips ? '' : ' · 空'}</span> : null}
            </div> : null}
            {pinned ? <div className="creative-copilot-pin"><span>固定目标</span><strong title={pinned.label}>{pinned.label}</strong><button type="button" className="btn btn-ghost" onClick={clearPin}><PinOff size={12} />解除</button></div> : null}
          </div>

          {transition?.kind === 'changed' ? (
            <div className="creative-copilot-context-change" role="status">
              <div><strong>上下文已变化</strong><p>{contextChangeSummary(transition.previous, transition.next) || `从「${contextLabel(transition.previous)}」切到「${contextLabel(transition.next)}」。`}</p></div>
              <div className="creative-copilot-context-actions">
                <button type="button" className="btn btn-primary" onClick={() => chooseContext('use_current')}>使用新上下文</button>
                <button type="button" className="btn" onClick={() => chooseContext('pin_previous')}><Pin size={12} />固定旧目标</button>
              </div>
            </div>
          ) : transition?.kind === 'pinned' ? (
            <div className="creative-copilot-context-change" role="status">
              <div><strong>继续使用固定目标</strong><p>当前界面已切到「{contextLabel(transition.next)}」，发送仍会使用固定目标。</p></div>
              <div className="creative-copilot-context-actions">
                <button type="button" className="btn" onClick={clearPin}>改用当前上下文</button>
                <button type="button" className="btn btn-primary" onClick={() => chooseContext('keep_pinned')}>保持固定</button>
              </div>
            </div>
          ) : null}

          <div ref={logRef} className="creative-copilot-log" role="log" aria-live="polite" onScroll={handleLogScroll}>
            <section className="creative-copilot-card-section" aria-label="计划与后台任务">
              <div className="creative-copilot-section-head">
                <div><strong>计划与任务</strong><small>{plans.length} 个计划 · {jobs.length} 个后台任务</small></div>
                <button type="button" className="btn btn-ghost" disabled={plansLoading || !!busyCard} onClick={() => void refreshPlanCards(true)}>
                  {plansLoading ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}刷新
                </button>
              </div>
              {planError ? <p className="creative-copilot-error" role="alert">{planError}</p> : null}
              {!plansLoading && plans.length === 0 && jobs.length === 0 ? <div className="creative-copilot-card-empty"><ListChecks size={16} /><span>暂无计划或后台任务。提案审阅后会保存在这里，导出任务启动后会出现在下方。</span></div> : null}
              {plans.map((plan) => {
                const confirmation = pendingConfirmation?.kind === 'plan' && pendingConfirmation.planId === plan.plan_id ? pendingConfirmation : null;
                const canExecute = plan.status === 'pending_confirmation' && ['creative_goal', 'creative_sections', 'timeline_commands', 'creative_review', 'render_job'].includes(plan.kind);
                const canUndo = plan.status === 'applied' && ['creative_goal', 'creative_sections', 'timeline_commands'].includes(plan.kind);
                const canReject = ['reviewed', 'pending_confirmation', 'blocked', 'stale'].includes(plan.status);
                const commandCount = plan.timeline_plan?.commands?.length || 0;
                const sourceText = proposalText(String(plan.source_text || plan.summary || '')).trim();
                const impactSummaries = (plan.impact || []).map((item) => String(item.summary || '').trim()).filter(Boolean);
                return (
                  <article key={plan.plan_id} className="creative-copilot-plan" data-plan-id={plan.plan_id} data-status={plan.status} data-kind={plan.kind}>
                    <header className="creative-copilot-plan-head" data-card="proposal">
                      <div>
                        <span>Proposal · 提案</span>
                        <strong>{plan.title || '创作副驾建议'}</strong>
                      </div>
                      <small className="creative-copilot-plan-status">{planStatusLabel(plan.status)}</small>
                    </header>
                    <div className="creative-copilot-card-meta">
                      {plan.stage ? <span>{copilotStageLabel(plan.stage as CopilotContextSnapshot['stage'])}</span> : null}
                      {plan.base_creative_revision ? <span>创作稿第 {plan.base_creative_revision} 版</span> : null}
                      {plan.base_timeline_revision ? <span>时间线第 {plan.base_timeline_revision} 版</span> : null}
                    </div>
                    {impactSummaries.length ? <ul className="creative-copilot-impact-list">{impactSummaries.map((summary) => <li key={summary}>{summary}</li>)}</ul> : null}
                    {sourceText ? (
                      <details className="creative-copilot-plan-source">
                        <summary>查看原始提案</summary>
                        <p>{sourceText}</p>
                      </details>
                    ) : null}
                    <section className="creative-copilot-action-plan" data-card="action_plan">
                      <header><span>Action Plan · 动作计划</span><small>{planKindLabel(plan.kind)}</small></header>
                      <dl>
                        <div><dt>执行方式</dt><dd>{canExecute || canUndo ? '插件校验版本后由用户确认执行' : '仅供审阅，不会自动执行'}</dd></div>
                        {commandCount ? <div><dt>时间线命令</dt><dd>{commandCount} 条</dd></div> : null}
                        {plan.section ? <div><dt>草稿范围</dt><dd>{plan.section === 'storyboard' ? '分镜' : '故事与脚本'}</dd></div> : null}
                        {plan.render_plan?.timeline_revision ? <div><dt>导出基线</dt><dd>时间线第 {plan.render_plan.timeline_revision} 版</dd></div> : null}
                        {plan.applied_revision ? <div><dt>应用版本</dt><dd>第 {plan.applied_revision} 版</dd></div> : null}
                        {plan.review_status ? <div><dt>复核结果</dt><dd>{plan.review_status === 'passed' ? '通过' : '有待处理项'}</dd></div> : null}
                        {plan.job_id ? <div><dt>后台任务</dt><dd>{plan.job_id}</dd></div> : null}
                        {plan.undone_revision ? <div><dt>撤销版本</dt><dd>第 {plan.undone_revision} 版</dd></div> : null}
                      </dl>
                      {(plan.blockers || []).length ? <ul className="creative-copilot-blockers">{plan.blockers!.map((blocker) => <li key={blocker}><AlertTriangle size={12} />{cardBlockerLabel(blocker)}</li>)}</ul> : null}
                      {(plan.warnings || []).length ? <ul className="creative-copilot-warnings">{plan.warnings!.map((warning) => <li key={warning}>{warning}</li>)}</ul> : null}
                      <div className="creative-copilot-card-actions">
                        {canExecute ? confirmation?.action === 'apply' ? (
                          <><button type="button" className="btn btn-primary" disabled={!!busyCard} onClick={() => void executePlanAction(plan, 'apply')}><CheckCircle2 size={12} />{planApplyLabel(plan)}</button><button type="button" className="btn" disabled={!!busyCard} onClick={() => setPendingConfirmation(null)}>取消</button></>
                        ) : <button type="button" className="btn btn-primary" disabled={!!busyCard} onClick={() => requestPlanAction(plan, 'apply')}><CheckCircle2 size={12} />{planApplyLabel(plan)}…</button> : null}
                        {canUndo ? confirmation?.action === 'undo' ? (
                          <><button type="button" className="btn" disabled={!!busyCard} onClick={() => void executePlanAction(plan, 'undo')}><RotateCcw size={12} />确认撤销</button><button type="button" className="btn btn-ghost" disabled={!!busyCard} onClick={() => setPendingConfirmation(null)}>取消</button></>
                        ) : <button type="button" className="btn" disabled={!!busyCard} onClick={() => requestPlanAction(plan, 'undo')}><RotateCcw size={12} />撤销…</button> : null}
                        {canReject ? <button type="button" className="btn btn-ghost" disabled={!!busyCard} onClick={() => void executePlanAction(plan, 'reject')}><Trash2 size={12} />拒绝</button> : null}
                        {confirmation?.action === 'apply' ? <small>{planApplyConsequence(plan)}</small> : null}
                        {confirmation?.action === 'undo' ? <small>撤销会生成新的恢复版本，不删除历史。</small> : null}
                      </div>
                    </section>
                  </article>
                );
              })}
              {jobs.map((job) => {
                const confirmation = pendingConfirmation?.kind === 'job' && pendingConfirmation.jobId === job.job_id ? pendingConfirmation : null;
                const active = jobIsActive(job.status);
                return (
                  <article key={job.job_id} className="creative-copilot-job" data-card="job" data-status={job.status}>
                    <header><span>Job · 后台任务</span><small>{jobStatusLabel(job.status)}</small></header>
                    <div className="creative-copilot-job-title"><strong>{jobStageLabel(job.stage)}</strong><code>{job.job_id}</code></div>
                    <div className="creative-copilot-progress" role="progressbar" aria-label="任务进度" aria-valuemin={0} aria-valuemax={100} aria-valuenow={jobProgress(job)}><i style={{transform: `scaleX(${jobProgress(job) / 100})`}} /></div>
                    <div className="creative-copilot-card-meta"><span>{jobProgress(job)}%</span>{job.updated_at ? <span>更新于 {shortTime(job.updated_at)}</span> : null}{job.artifact_id ? <span>产物 {job.artifact_id}</span> : null}</div>
                    {job.message ? <p>{job.message}</p> : null}
                    <div className="creative-copilot-card-actions">
                      <button type="button" className="btn btn-ghost" disabled={!!busyCard} onClick={() => void refreshJobCard(job)}><RefreshCw size={12} />刷新</button>
                      {job.stage === 'render' && active ? confirmation ? (
                        <><button type="button" className="btn btn-danger" disabled={!!busyCard} onClick={() => void cancelJobCard(job)}><Square size={12} />确认取消</button><button type="button" className="btn btn-ghost" disabled={!!busyCard} onClick={() => setPendingConfirmation(null)}>返回</button></>
                      ) : <button type="button" className="btn" disabled={!!busyCard} onClick={() => requestJobCancel(job)}><Square size={12} />取消任务…</button> : null}
                      {confirmation ? <small>取消只停止仍在运行的任务，已完成产物不会回滚。</small> : null}
                    </div>
                  </article>
                );
              })}
            </section>

            <div className="creative-copilot-section-divider"><span>会话</span></div>
            {turns.length === 0 ? <div className="creative-copilot-empty-log"><Pin size={18} /><strong>创作稿会记住这条会话</strong><p>可以要求解释、检查或提出修改。提案审阅后会进入上方持久计划，不会由模型直接执行。</p></div> : null}
            {turns.map((turn) => {
              const savedPlan = plans.find((plan) => plan.request === turn.requestId);
              const staging = busyCard === `stage:${turn.requestId}`;
              return (
                <article key={turn.requestId} className="creative-copilot-turn">
                  {turn.prompt ? <p className="creative-copilot-user">{turn.prompt}</p> : null}
                  <div className="creative-copilot-assistant" data-state={turn.state}>
                    <div className="creative-copilot-assistant-meta"><span>副驾</span><small>{turnStateLabel(turn.state)}</small></div>
                    {turn.reply && turn.reply !== turn.proposal?.text ? <p>{turn.reply}</p> : turn.state === 'sending' || turn.state === 'queued' || turn.state === 'running' ? <p className="creative-copilot-working"><Loader2 size={13} className="animate-spin" />正在处理…</p> : null}
                    {turn.questions?.length ? <div className="creative-copilot-question" data-card="clarification"><strong>需要你澄清</strong>{turn.questions.map((question, index) => <p key={question.id || index}>{question.header ? <b>{question.header}：</b> : null}{question.text || '请补充必要信息。'}</p>)}</div> : null}
                    {turn.proposal && turn.proposalState !== 'dismissed' ? (
                      <div className="creative-copilot-proposal" data-card="proposal_draft">
                        <header><strong>建议草稿</strong><small>{savedPlan ? '已保存为计划' : '等待审阅'}</small></header>
                        <p>{turn.proposal.text}</p>
                        <div className="creative-copilot-card-actions">
                          <button type="button" className="btn btn-primary" disabled={staging || !!savedPlan || !!busyCard} onClick={() => void stageProposal(turn)}>
                            {staging ? <Loader2 size={12} className="animate-spin" /> : <ListChecks size={12} />}{savedPlan ? '计划已保存' : '审阅并保存计划'}
                          </button>
                          {!savedPlan ? <button type="button" className="btn btn-ghost" disabled={staging || !!busyCard} onClick={() => setTurns((current) => current.map((item) => item.requestId === turn.requestId ? {...item, proposalState: 'dismissed'} : item))}>忽略</button> : null}
                        </div>
                      </div>
                    ) : null}
                    {turn.proposalState === 'dismissed' ? <small className="creative-copilot-dismissed">该建议已忽略，没有写入工程。</small> : null}
                    {turn.error ? <p className="creative-copilot-error" role="alert">{turn.error}</p> : null}
                  </div>
                </article>
              );
            })}
          </div>

          <form className="creative-copilot-compose" onSubmit={(event) => { event.preventDefault(); void send(); }}>
            <label htmlFor={inputId}>给副驾的要求</label>
            <textarea ref={inputRef} id={inputId} className="field-textarea" rows={3} maxLength={8000} value={draft} disabled={watching || restoring || sending || transition?.kind === 'changed'} onChange={(event) => setDraft(event.target.value)} placeholder="例如：检查当前镜头为什么节奏拖沓，并给出三个修改方向" />
            <div className="creative-copilot-compose-actions">
              <p role="status" aria-live="polite">{!sdk?.create ? '当前环境无法连接副驾会话。' : restoring ? '正在恢复会话…' : status}</p>
              {watching ? <button type="button" className="btn" onClick={() => void stop()} disabled={!activeRequest}><Square size={12} />停止</button> : <button type="submit" className="btn btn-primary" disabled={!draft.trim() || sending || restoring || !sdk?.create || !approvedContext || transition?.kind === 'changed' || transition?.kind === 'blocked'}><Send size={12} />{sending ? '发送中…' : '发送'}</button>}
            </div>
            {error ? <p className="creative-copilot-error" role="alert">{error}</p> : null}
          </form>
        </>
      )}
    </section>
  );

  return createPortal(
    <>
      {open && layout.mode !== 'docked' ? <div className="creative-copilot-backdrop" aria-hidden="true" onClick={() => onOpenChange(false)} /> : null}
      {open ? panel : null}
      {!open && showLauncher ? <button type="button" className="creative-copilot-launcher" onClick={() => onOpenChange(true)} aria-label="打开创作副驾"><Sparkles size={14} /><span>副驾</span>{hasAttention ? <i /> : null}</button> : null}
    </>,
    document.body,
  );
}

function contextLabel(context: CopilotContextSnapshot) {
  return [
    copilotStageLabel(context.stage),
    copilotSelectionLabel(context.selection),
    `创作稿第 ${context.creative.revision} 版`,
    context.project ? `项目第 ${context.project.revision} 版` : '',
    context.timeline ? `时间线第 ${context.timeline.revision} 版` : '',
  ].filter(Boolean).join(' · ');
}


function turnStateLabel(state: string) {
  if (state === 'completed') return '已完成';
  if (state === 'failed') return '失败';
  if (state === 'canceled') return '已停止';
  if (state === 'delivery_unknown' || state === 'outcome_unknown' || state === 'observation_timeout') return '待核对';
  if (state === 'queued') return '已排队';
  if (state === 'running' || state === 'sending') return '处理中';
  return '处理中';
}

function planStatusLabel(status: string) {
  return {
    reviewed: '待审阅',
    pending_confirmation: '待确认',
    blocked: '已阻止',
    stale: '已过期',
    applied: '已应用',
    undone: '已撤销',
    rejected: '已拒绝',
  }[status] || status;
}

function planKindLabel(kind: string) {
  if (kind === 'creative_goal') return '创作目标';
  if (kind === 'creative_sections') return '创作草稿';
  if (kind === 'timeline_commands') return '时间线动作';
  if (kind === 'creative_review') return '创作复核';
  if (kind === 'render_job') return '导出任务';
  return '审阅建议';
}

function planApplyLabel(plan: CopilotPlan) {
  if (plan.kind === 'creative_review') return '确认运行复核';
  if (plan.kind === 'render_job') return '确认启动导出';
  return '确认应用';
}

function planApplyConsequence(plan: CopilotPlan) {
  if (plan.kind === 'creative_review') return '复核会生成新的创作稿版本和检查意见，不会自动修改正文。';
  if (plan.kind === 'render_job') return '确认后会启动后台导出 Job；可在 Job 卡刷新状态或取消。';
  if (plan.kind === 'creative_sections') return '确认后会写入所选创作稿分区；应用后仍可撤销。';
  return '确认后会写入当前创作稿或时间线；应用后仍可撤销。';
}

function jobStatusLabel(status: string) {
  return {
    queued: '已排队',
    preparing: '准备中',
    encoding: '编码中',
    mastering: '封装中',
    verifying: '校验中',
    running: '处理中',
    waiting_adapter: '等待执行器',
    completed: '已完成',
    failed: '失败',
    cancelled: '已取消',
  }[status] || status;
}

function jobStageLabel(stage?: string) {
  if (stage === 'render') return '导出';
  if (stage === 'preview') return '预览';
  if (stage === 'storyboard') return '故事板';
  return stage || '后台任务';
}

function jobIsActive(status: string) {
  return !['completed', 'failed', 'cancelled'].includes(status);
}

function jobProgress(job: CopilotJob) {
  const value = Number(job.progress);
  return Number.isFinite(value) ? Math.max(0, Math.min(100, Math.round(value))) : 0;
}

function shortTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat('zh-CN', {month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit'}).format(date);
}

function cardBlockerLabel(blocker: string) {
  return {
    USER_CONFIRMATION_REQUIRED: '需要用户确认',
    TIMELINE_REVISION_CHANGED: '时间线版本已经变化',
    CREATIVE_CHANGED_SINCE_PROPOSAL: '创作稿在提案后已经变化',
    CREATIVE_CHANGED_SINCE_APPLY: '创作稿在应用后已经变化',
    PLAN_NOT_READY: '计划尚未准备好',
    PROJECT_REQUIRED: '缺少项目上下文',
    TIMELINE_UNAVAILABLE: '时间线不可用',
    PLAN_HAS_NO_COMMANDS: '计划没有可执行命令',
    PLAN_IS_REVIEW_ONLY: '当前阶段仅支持审阅',
    PLAN_ALREADY_EXECUTED: '计划已经执行，不能再拒绝',
    PLAN_NOT_APPLIED: '计划尚未应用',
    TIMELINE_CHANGED_SINCE_APPLY: '应用后时间线已经变化',
    UNDO_SNAPSHOT_MISSING: '撤销快照缺失',
    PROJECT_TIMELINE_REQUIRED: '需要已保存项目和当前时间线',
    TIMELINE_HAS_NO_CLIPS: '时间线没有可导出的画面片段',
    PROJECT_REVISION_CHANGED: '项目版本已经变化',
    PROJECT_UNAVAILABLE: '项目不可用',
    RENDER_START_BLOCKED: '导出任务未能启动',
    PLAN_IS_NOT_UNDOABLE: '该计划不支持撤销',
    USE_CREATIVE_REVISION_HISTORY: '请在创作稿版本历史中恢复',
    CANCEL_JOB_FROM_JOB_CARD: '请在 Job 卡取消任务',
  }[blocker] || blocker.replaceAll('_', ' ');
}
