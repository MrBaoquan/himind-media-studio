import {useEffect, useId, useLayoutEffect, useRef, useState} from 'react';
import {ArrowLeft, Palette, X} from 'lucide-react';
import {creativeConversationMessage, styleReferenceText, type StyleContext} from './style-conversation';
import './creative-conversation.css';

type Target = {kind: string; id: string; version: string};
type Context = {target: Target; label: string; proposal_schema: string};
type Receipt = {requestId: string; proposalSchema: string};
type Turn = Receipt & {target: Target};
type Result = {state: string; text?: string; proposal?: {schema: string; text: string}};
type Session = {
  resolve(target: Target): Promise<Context>;
  send(input: {requestId: string; target: Target; message: string}): Promise<{runtime_provider: string}>;
  observe(turn: Receipt, options: {signal: AbortSignal; onStatus(result: Result): void}): Promise<Result>;
  stop(requestId: string): Promise<unknown>;
};
type SDK = {
  create(options: {workspace: string}): Session;
  observationError(error: unknown): boolean;
};
export type CreativeConversationProposal = {schema: string; text: string; target: Target; request: string};
type Message = {query: string; revision: string; reply?: string; proposal?: CreativeConversationProposal; disposition?: string};

export function creativeConversationSDK() {
  return (window as Window & {HiMindConversation?: SDK}).HiMindConversation;
}

function errorMessage(error: unknown) {
  const reason = error instanceof Error ? error.message : String(error);
  if (reason.includes('CONTEXT_STALE')) return '创作稿已更新。重新打开创作稿后再发起对话。';
  if (/MODEL_ROUTE|AUTH_REQUIRED/.test(reason)) return '无法连接模型，请在 Agent 的 AI 连接中检查。';
  if (reason.includes('CONTEXT_TOO_LARGE')) return '本轮上下文超过 8 KB，请缩小创作范围。';
  return reason;
}

export function CreativeConversation({workspace, draftId, title, revision, goal, open, returnToLibrary, style, onStyleChange, onStyleSent, onClose, onReturnToShot, onReview}: {
  workspace: string;
  draftId: string;
  title: string;
  revision: number;
  goal: string;
  open: boolean;
  returnToLibrary: boolean;
  style?: StyleContext;
  onStyleChange(style?: StyleContext): void;
  onStyleSent(style: StyleContext): void;
  onClose(): void;
  onReturnToShot?(id: string): void;
  onReview(proposal: CreativeConversationProposal): Promise<void>;
}) {
  const nameId = useId();
  const inputId = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const input = useRef<HTMLTextAreaElement>(null);
  const latest = useRef<HTMLDivElement>(null);
  const observer = useRef<AbortController | null>(null);
  const session = useRef<Session | null>(null);
  const [draft, setDraft] = useState('');
  const [turn, setTurn] = useState<Turn | null>(null);
  const [messages, setMessages] = useState<Message[]>([]);
  const [status, setStatus] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  const [watching, setWatching] = useState(false);
  const [stopping, setStopping] = useState(false);
  const [reviewing, setReviewing] = useState(false);

  useLayoutEffect(() => {
    const node = dialog.current;
    if (open && node && !node.open) {
      node.showModal();
      input.current?.focus();
    } else if (!open && node?.open) node.close();
  }, [open]);
  useEffect(() => () => observer.current?.abort(), []);
  useEffect(() => {
    if (open) latest.current?.scrollIntoView({block: 'nearest'});
  }, [messages.length, messages.at(-1)?.reply, messages.at(-1)?.proposal, open]);

  async function watch(active: Turn) {
    if (!session.current || observer.current) return;
    const controller = new AbortController();
    observer.current = controller;
    setWatching(true);
    setError('');
    try {
      const result = await session.current.observe(active, {
        signal: controller.signal,
        onStatus: (item) => setStatus(item.state === 'running' ? '正在生成创作目标…'
          : item.state === 'stopping' ? '正在等待停止回执…' : '正在核对本轮状态…'),
      });
      if (result.state === 'completed') {
        setMessages((rows) => rows.map((row) => row === rows.at(-1) ? {
          ...row,
          reply: result.proposal?.text || result.text,
          proposal: result.proposal ? {...result.proposal, target: active.target, request: active.requestId} : undefined,
        } : row));
        setStatus(result.proposal ? '提案待审阅' : '本轮没有可审阅的提案。');
        setTurn(null);
      } else if (['canceled', 'failed', 'rejected'].includes(result.state)) {
        setStatus(result.state === 'canceled' ? '本轮已停止。' : '本轮未完成。');
        setTurn(null);
      } else {
        setStatus('投递状态待确认，可再次核对或在 Agent 中查看对话记录。');
      }
    } catch (cause) {
      if (!controller.signal.aborted) setError(errorMessage(cause));
    } finally {
      observer.current = null;
      setWatching(false);
    }
  }

  async function send() {
    const sdk = creativeConversationSDK();
    const message = creativeConversationMessage(draft, style?.reference, style?.scope === 'shot' ? style.shot : undefined);
    if (!sdk || !message || busy || turn || reviewing) return;
    setBusy(true);
    setError('');
    setStatus('正在读取创作稿…');
    const requestId = crypto.randomUUID();
    try {
      const client = session.current ??= sdk.create({workspace});
      const context = await client.resolve({kind: 'creative-goal', id: draftId, version: String(revision)});
      const active = {requestId, proposalSchema: context.proposal_schema, target: context.target};
      setStatus('正在投递…');
      try {
        await client.send({requestId, target: context.target, message});
      } catch (cause) {
        if (!sdk.observationError(cause)) throw cause;
      }
      setMessages((rows) => [...rows, {query: message, revision: context.target.version}]);
      setDraft('');
      if (style) onStyleSent(style);
      setTurn(active);
      void watch(active);
    } catch (cause) {
      setStatus('');
      setError(errorMessage(cause));
    } finally {
      setBusy(false);
    }
  }

  async function stop() {
    if (!session.current || !turn || stopping) return;
    setStopping(true);
    try {
      await session.current.stop(turn.requestId);
      if (observer.current) setStatus('正在等待停止回执…');
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setStopping(false);
    }
  }

  function resolveProposal(request: string, disposition: string) {
    setMessages((rows) => rows.map((row) => row.proposal?.request === request ? {...row, proposal: undefined, disposition} : row));
  }

  async function review(proposal: CreativeConversationProposal) {
    setReviewing(true);
    setError('');
    try {
      await onReview(proposal);
      resolveProposal(proposal.request, '已送审');
      onClose();
    } catch (cause) {
      setError(errorMessage(cause));
    } finally {
      setReviewing(false);
    }
  }

  return (
    <dialog ref={dialog} className="creative-conversation" aria-labelledby={nameId} aria-modal={open || undefined}
      onCancel={(event) => { event.preventDefault(); onClose(); }}>
      <header className="creative-conversation-header">
        <div><h2 id={nameId}>改写创作目标</h2><p>{title} · 第 {revision} 版</p></div>
        <button type="button" className="btn btn-ghost" onClick={onClose}>{returnToLibrary ? <><ArrowLeft size={14} />返回风格库</> : '关闭'}</button>
      </header>
      <div className="creative-conversation-body">
        <section aria-label="当前创作目标" className="creative-conversation-goal"><strong>当前目标</strong><p>{goal || '尚未填写。'}</p></section>
        <section aria-label="对话记录" role="log" className="creative-conversation-log">
          {messages.map(({query, revision: sourceRevision, proposal, reply, disposition}, index) => (
            <article key={index}>
              <p className="creative-conversation-query"><span>你的要求 · 第 {sourceRevision} 版</span>{query}</p>
              {proposal ? (
                <section className="creative-conversation-proposal" aria-label="创作目标提案">
                  <h3>目标提案</h3><p>{proposal.text}</p>
                  <div><button type="button" className="btn btn-primary" disabled={reviewing} onClick={() => void review(proposal)}>审阅改动</button>
                    <button type="button" className="btn" disabled={reviewing} onClick={() => resolveProposal(proposal.request, '已放弃')}>放弃</button></div>
                </section>
              ) : reply ? <><p className="creative-conversation-reply">{reply}</p>{disposition ? <small>{disposition}</small> : null}</> : null}
            </article>
          ))}
          <div ref={latest} />
        </section>
      </div>
      <form className="creative-conversation-form" onSubmit={(event) => { event.preventDefault(); void send(); }}>
        {style ? <div className="creative-conversation-style" aria-label="已带入风格">
          <div className="creative-style-selection">
            <Palette size={16} aria-hidden="true" />
            <strong>{style.reference.name}</strong>
            <select aria-label="风格使用范围" className="field-input" value={style.scope} disabled={busy}
              onChange={event => onStyleChange({...style, scope: event.target.value === 'shot' ? 'shot' : 'project'})}>
              <option value="project">全片</option>
              {style.shot ? <option value="shot">{style.shot.label}</option> : null}
            </select>
            <button type="button" className="icon-btn" aria-label="移除风格" title="移除风格" disabled={busy}
              onClick={() => {onStyleChange(undefined); input.current?.focus();}}><X size={15} /></button>
          </div>
          <details><summary>查看发送的风格信息</summary>
            <p>{styleReferenceText(style.reference, style.scope === 'shot' ? style.shot : undefined)}</p>
          </details>
          {style.scope === 'shot' && style.shot && onReturnToShot ? <button type="button" className="btn btn-ghost"
            onClick={() => onReturnToShot(style.shot!.id)}><ArrowLeft size={14} />返回镜头</button> : null}
        </div> : null}
        <label htmlFor={inputId}>修改要求</label>
        <textarea ref={input} id={inputId} className="field-textarea" rows={3} maxLength={2000} disabled={busy}
          value={draft} onChange={(event) => setDraft(event.target.value)} placeholder={style ? '补充主题、想保留的效果或需要强调的镜头' : '例如：把目标写得更具体，明确观众和故事落点'} />
        <div className="creative-conversation-actions">
          <p role="status">{status}</p>
          {turn ? watching ? <button type="button" className="btn" disabled={stopping} onClick={() => void stop()}>停止</button>
            : <button type="button" className="btn" onClick={() => void watch(turn)}>核对状态</button>
            : <button type="submit" className="btn btn-primary" disabled={busy || reviewing || (!style && !draft.trim())}>发送</button>}
        </div>
        {error ? <p role="alert" className="creative-conversation-error">{error}</p> : null}
      </form>
    </dialog>
  );
}

