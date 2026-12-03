import {useEffect, useRef, useState, type RefObject} from 'react';
import {AlertTriangle, CheckCircle2, ExternalLink, Film, Library, LoaderCircle, RefreshCw, ScanSearch, Square, UploadCloud, X} from 'lucide-react';
import type {Timeline} from './timeline/types';
import {cancelDavinciRender, captureDavinciQA, prepareDavinciHandoff, probeDavinciResolve, renderDavinciTimeline, roundtripDavinciTimeline, sendHandoffToDavinci, validateDavinciHandoff, type HandoffValidation, type DavinciQAResult, type DavinciRenderResult, type DavinciRoundtripResult, type DavinciSendResult} from './nle-bridge';
import {callCapability} from '../api/capability';
import {UserError} from '../components/ui';
import type {DavinciProbe, NleHandoffResult} from '../utils/davinci-nle';
import {davinciActionAvailability, davinciRenderSpecification, nleExchangeMessage} from '../utils/davinci-nle';

type LibraryRecord = {id: string; name: string; access_mode?: string; state?: string};
type RegisteredArtifact = {artifact_id: string; title?: string; path: string; size?: number; sha256?: string};

export function DavinciHandoffPanel({workspace, projectId, projectName, timeline, dirty, onClose, onPrepared, onRoundtrip, returnFocusRef}: {
  workspace: string;
  projectId: string;
  projectName: string;
  timeline: Timeline;
  dirty: boolean;
  onClose: () => void;
  onPrepared: (result: NleHandoffResult) => void;
  onRoundtrip: (timeline: Timeline) => void;
  returnFocusRef: RefObject<HTMLButtonElement | null>;
}) {
  const [probe, setProbe] = useState<DavinciProbe | null>(null);
  const [probeBusy, setProbeBusy] = useState(false);
  const [prepareBusy, setPrepareBusy] = useState(false);
  const [validationBusy, setValidationBusy] = useState(false);
  const [validation, setValidation] = useState<HandoffValidation | null>(null);
  const [validationError, setValidationError] = useState('');
  const [sendBusy, setSendBusy] = useState(false);
  const [renderBusy, setRenderBusy] = useState(false);
  const [renderCancelBusy, setRenderCancelBusy] = useState(false);
  const [adoptBusy, setAdoptBusy] = useState(false);
  const [handoff, setHandoff] = useState<NleHandoffResult | null>(null);
  const [sendResult, setSendResult] = useState<DavinciSendResult | null>(null);
  const [renderResult, setRenderResult] = useState<DavinciRenderResult | null>(null);
  const [qaBusy, setQaBusy] = useState(false);
  const [qaResult, setQaResult] = useState<DavinciQAResult | null>(null);
  const [qaError, setQaError] = useState('');
  const [roundtripBusy, setRoundtripBusy] = useState(false);
  const [roundtripResult, setRoundtripResult] = useState<DavinciRoundtripResult | null>(null);
  const [roundtripError, setRoundtripError] = useState('');
  const [renderProgress, setRenderProgress] = useState({percent: 0, status: ''});
  const [artifact, setArtifact] = useState<RegisteredArtifact | null>(null);
  const [libraries, setLibraries] = useState<LibraryRecord[]>([]);
  const [libraryID, setLibraryID] = useState('');
  const [adoptMessage, setAdoptMessage] = useState('');
  const [error, setError] = useState('');
  const [sendError, setSendError] = useState('');
  const [renderError, setRenderError] = useState('');
  const [reclaimError, setReclaimError] = useState('');
  const dialogRef = useRef<HTMLDivElement | null>(null);
  const closeRef = useRef<HTMLButtonElement | null>(null);
  const timelineContextRef = useRef({timeline, dirty});
  timelineContextRef.current = {timeline, dirty};
  const actionLockRef = useRef(false);
  const mountedRef = useRef(true);
  const interactionBusy = prepareBusy || validationBusy || sendBusy || renderBusy || qaBusy || roundtripBusy || adoptBusy;
  const canRender = sendResult?.state === 'ready' || sendResult?.state === 'existing';
  const renderSpecification = handoff ? davinciRenderSpecification(handoff) : null;
  const renderDescription = renderSpecification ? `按 ${renderSpecification.width}×${renderSpecification.height} / ${renderSpecification.frameRateLabel} / MP4 H.264 渲染到本次会话目录。` : '精剪包画面或帧率无效，请重新准备精剪包。';
  const actions = davinciActionAvailability({busy: interactionBusy, dirty, online: probe?.running === true,
    revision: timeline.revision, handoff, sent: canRender, artifact: !!artifact, library: !!libraryID,
    invalid: validation?.state === 'blocked' || !!validationError});

  function beginAction(allowed: boolean) {
    if (!allowed || actionLockRef.current) return false;
    actionLockRef.current = true;
    return true;
  }

  useEffect(() => {
    mountedRef.current = true;
    const previous = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    closeRef.current?.focus();
    return () => {
      mountedRef.current = false;
      window.setTimeout(() => {
        const target = returnFocusRef.current ?? document.querySelector<HTMLButtonElement>('[data-testid="timeline-davinci-open"]') ?? (previous?.isConnected ? previous : null);
        target?.focus();
      }, 50);
    };
  }, []);

  useEffect(() => {
    function keydown(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        event.preventDefault();
        if (!interactionBusy && !actionLockRef.current) onClose();
        return;
      }
      if (event.key !== 'Tab' || !dialogRef.current) return;
      const focusable = Array.from(dialogRef.current.querySelectorAll<HTMLElement>('button:not([disabled]), input:not([disabled]), select:not([disabled]), [tabindex]:not([tabindex="-1"])'));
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
    }
    window.addEventListener('keydown', keydown);
    return () => window.removeEventListener('keydown', keydown);
  }, [onClose, interactionBusy]);

  async function refreshStatus() {
    if (interactionBusy || probeBusy || actionLockRef.current) return;
    setProbeBusy(true);
    setProbe(null);
    try {
      setProbe(await probeDavinciResolve());
    } finally {
      setProbeBusy(false);
    }
  }

  useEffect(() => {
    void refreshStatus();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function loadLibraries() {
    try {
      const result = await callCapability<{libraries?: LibraryRecord[]}>('media-library.repository.list', {});
      const next = (result.libraries ?? []).filter((item) => item.access_mode !== 'read_only');
      setLibraries(next);
      setLibraryID((current) => next.some((item) => item.id === current) ? current : (next[0]?.id || ''));
    } catch {
      setLibraries([]);
    }
  }

  async function prepare() {
    if (!beginAction(actions.prepare)) return;
    setPrepareBusy(true);
    setValidation(null);
    setValidationError('');
    setError('');
    setHandoff(null);
    setSendResult(null);
    setRenderResult(null);
    setQaResult(null);
    setQaError('');
    setRoundtripResult(null);
    setRoundtripError('');
    setArtifact(null);
    setAdoptMessage('');
    setSendError('');
    setRenderError('');
    setReclaimError('');
    try {
      const result = await prepareDavinciHandoff({workspace, projectId, expectedRevision: timeline.revision});
      setHandoff(result);
      if (result.state === 'ready' && mountedRef.current) onPrepared(result);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      actionLockRef.current = false;
      setPrepareBusy(false);
    }
  }

  async function checkCurrentHandoff() {
    if (!handoff) throw new Error('请先准备精剪包。');
    const baseline = JSON.stringify(timeline);
    try {
      const result = await validateDavinciHandoff({workspace, projectId, handoff});
      if (!mountedRef.current || timelineContextRef.current.dirty || JSON.stringify(timelineContextRef.current.timeline) !== baseline) throw new Error('项目或时间线已变化，请重新准备精剪包。');
      setValidation(result);
      if (result.state !== 'ready') throw new Error(result.blockers.map(nleExchangeMessage).join('；') || '精剪包校验未通过，请重新准备。');
      setValidationError('');
    } catch (reason) {
      if (mountedRef.current) setValidationError(reason instanceof Error ? reason.message : String(reason));
      throw reason;
    }
  }

  async function validatePackage() {
    if (!beginAction(actions.validate)) return;
    setValidationBusy(true); setValidationError('');
    try {await checkCurrentHandoff();}
    catch { /* checkCurrentHandoff retains the actionable error. */ }
    finally {actionLockRef.current = false; setValidationBusy(false);}
  }

  async function sendToResolve() {
    if (!handoff || !beginAction(actions.send)) return;
    setSendBusy(true);
    setSendError('');
    setSendResult(null);
    setRenderResult(null);
    setQaResult(null);
    setQaError('');
    try {
      await checkCurrentHandoff();
      const result = await sendHandoffToDavinci(handoff);
      setSendResult(result);
      if (result.state === 'ready' || result.state === 'existing') void loadLibraries();
    } catch (reason) {
      setSendError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      actionLockRef.current = false;
      setSendBusy(false);
    }
  }

  async function render() {
    if (!handoff || !sendResult || !beginAction(actions.render && renderResult?.state !== 'ready')) return;
    setRenderBusy(true);
    setRenderCancelBusy(false);
    setRenderError('');
    setRenderResult(null);
    setArtifact(null);
    setReclaimError('');
    setAdoptMessage('');
    setRenderProgress({percent: 0, status: '准备渲染'});
    try {
      await checkCurrentHandoff();
      const result = await renderDavinciTimeline({
        handoff,
        sent: sendResult,
        onProgress: (percent, status) => setRenderProgress({percent, status}),
      });
      setRenderResult(result);
      if (result.state === 'ready') {
        try {
          const registered = await callCapability<{artifact: RegisteredArtifact}>('media.workbench.artifact.register', {
            workspace_root: workspace,
            project_id: projectId,
            path: result.output_path,
            type: 'video/mp4',
            title: `${handoff.project_name} · DaVinci 成片`,
            artifact_role: 'delivery',
            renderer: 'davinci-resolve',
          });
          setArtifact(registered.artifact);
          await loadLibraries();
        } catch (reason) {
          setReclaimError(reason instanceof Error ? reason.message : String(reason));
        }
      }
    } catch (reason) {
      setRenderError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      actionLockRef.current = false;
      setRenderBusy(false);
      setRenderCancelBusy(false);
    }
  }

  async function cancelRender() {
    if (!sendResult || !renderBusy || renderCancelBusy) return;
    setRenderCancelBusy(true);
    setRenderError('');
    try {
      const result = await cancelDavinciRender(sendResult);
      if (result.state === 'blocked') {
        setRenderError(result.error_detail || result.message);
      } else {
        setRenderProgress((current) => ({...current, status: result.message}));
      }
    } catch (reason) {
      setRenderError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setRenderCancelBusy(false);
    }
  }

  async function captureQA() {
    if (!handoff || !sendResult || !beginAction(actions.qa && qaResult?.state !== 'ready')) return;
    setQaBusy(true);
    setQaError('');
    setQaResult(null);
    try {
      await checkCurrentHandoff();
      const result = await captureDavinciQA({workspace, projectId, handoff, sent: sendResult});
      setQaResult(result);
      if (result.state === 'blocked') setQaError((result.blockers || []).join('；') || '画面检查证据未通过版本校验。');
    } catch (reason) {
      setQaError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      actionLockRef.current = false;
      setQaBusy(false);
    }
  }

  async function roundtrip() {
    if (!handoff || !sendResult || !beginAction(actions.roundtrip && roundtripResult?.state !== 'ready')) return;
    setRoundtripBusy(true);
    setRoundtripError('');
    setRoundtripResult(null);
    try {
      await checkCurrentHandoff();
      const result = await roundtripDavinciTimeline({workspace, projectId, handoff, sent: sendResult});
      setRoundtripResult(result);
      if (result.state === 'ready' && result.timeline && mountedRef.current) onRoundtrip(result.timeline as unknown as Timeline);
    } catch (reason) {
      setRoundtripError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      actionLockRef.current = false;
      setRoundtripBusy(false);
    }
  }

  async function adoptToLibrary() {
    if (!artifact || !beginAction(actions.adopt)) return;
    setAdoptBusy(true);
    setAdoptMessage('');
    try {
      await callCapability('media-library.asset.adopt', {
        library_id: libraryID,
        mode: 'copy',
        actor: 'media-workbench:davinci',
        items: [{
          local_path: artifact.path,
          kind: 'video',
          title: artifact.title || `${handoff?.project_name || projectName} · DaVinci 成片`,
          filename: artifact.path.split(/[\\/]/).pop() || '',
          tags: ['davinci-resolve', 'delivery', 'himind'],
        }],
      });
      setAdoptMessage('已采纳到媒体资源库。');
    } catch (reason) {
      setAdoptMessage(reason instanceof Error ? reason.message : String(reason));
    } finally {
      actionLockRef.current = false;
      setAdoptBusy(false);
    }
  }

  function requestClose() {
    if (!interactionBusy && !actionLockRef.current) onClose();
  }

  const statusTone = probeBusy ? 'loading' : probe?.running ? 'ready' : probe ? 'offline' : 'unknown';
  const qaColorManagement = qaResult?.grade_payload?.color_management as Record<string, unknown> | undefined;
  const qaColorSpace = String(qaColorManagement?.colorSpaceTimeline ?? '').trim();
  const qaNodeCount = Array.isArray(qaResult?.grade_payload?.nodes) ? qaResult.grade_payload.nodes.length : 0;
  return <div className="timeline-modal-backdrop" onClick={requestClose}>
    <div ref={dialogRef} className="davinci-handoff-dialog" role="dialog" aria-modal="true" aria-labelledby="davinci-handoff-title" onClick={(event) => event.stopPropagation()}>
      <header className="davinci-handoff-head">
        <div><span className="davinci-handoff-kicker">外部精剪</span><h2 id="davinci-handoff-title"><Film size={16} />DaVinci Resolve</h2></div>
        <button ref={closeRef} type="button" className="icon-btn" aria-label={interactionBusy ? '操作进行中，暂不能关闭' : '关闭 DaVinci 精剪面板'} aria-disabled={interactionBusy} title={interactionBusy ? '请等待当前操作完成，或先停止渲染' : '关闭'} onClick={requestClose}><X size={15} /></button>
      </header>

      <section className="davinci-status-band" data-tone={statusTone} role="status">
        <div className="davinci-status-icon">{probeBusy ? <LoaderCircle size={16} className="animate-spin" /> : probe?.running ? <CheckCircle2 size={16} /> : <AlertTriangle size={16} />}</div>
        <div><strong>{probeBusy ? '正在检测 Resolve…' : probe?.running ? `Resolve Studio ${probe.version || ''} 已连接` : probe ? 'Resolve 当前不可用' : '尚未检测 Resolve'}</strong><span>{probeBusy ? '正在读取 Resolve 连接状态。' : probe?.running ? '可以准备、发送和渲染精剪任务。' : probe?.error || '请先启动 DaVinci Resolve Studio。'}</span></div>
        <button type="button" className="btn h-7" onClick={() => void refreshStatus()} disabled={probeBusy || interactionBusy}><RefreshCw size={11} className={probeBusy ? 'animate-spin' : ''} />重新检测</button>
      </section>

      <section className="davinci-handoff-summary" aria-label="精剪包概要">
        <div><span>项目</span><strong>{projectName || projectId}</strong></div>
        <div><span>时间线</span><strong>第 {timeline.revision} 版</strong></div>
        <div><span>画面</span><strong>{timeline.canvas.width}×{timeline.canvas.height}</strong></div>
        <div><span>片段</span><strong>{timeline.tracks.reduce((sum, track) => sum + track.clips.length, 0)}</strong></div>
      </section>

      <div className="davinci-handoff-note"><AlertTriangle size={13} /><span>只生成不可修改的交换文件和独立 Resolve 工程，不覆盖已有工程。渲染结果会作为新成片资产回收。</span></div>
      {dirty ? <div className="davinci-handoff-blocker" role="alert"><strong>时间线有未保存修改</strong><span>保存后生成的精剪包才能与本项目版本一一对应。</span></div> : null}
      {actions.stale ? <div className="davinci-handoff-blocker" role="alert"><strong>精剪包版本已过期</strong><span>时间线已更新，请重新准备精剪包后再发送、渲染或回导。</span></div> : null}
      {error ? <div className="davinci-handoff-error"><UserError error={error} context="准备 DaVinci 精剪包" compact /></div> : null}

      {handoff ? <section className="davinci-handoff-result" data-state={handoff.state} aria-label="DaVinci 精剪包结果">
        <div className="davinci-handoff-result-head"><strong>{handoff.state === 'ready' ? '精剪包已准备' : '精剪包被阻断'}</strong><span>会话 {handoff.session_id} · {handoff.clip_count} 片段 · {handoff.media_count} 个媒体</span></div>
        {handoff.state === 'ready' ? <div className="davinci-handoff-list" data-tone={renderSpecification ? undefined : 'error'}><strong>渲染规格</strong><span>{renderDescription}</span></div> : null}
        <details className="davinci-handoff-details">
          <summary>交换文件与版本信息</summary>
          <dl>
            <dt>交换清单</dt><dd>{handoff.manifest_path}</dd>
            <dt>版本指纹</dt><dd>{handoff.timeline_sha256}</dd>
            {handoff.files.map((file) => <div className="davinci-handoff-file-row" key={file.format}><dt>{file.format === 'edl' ? '剪辑表' : file.format === 'otio-json' ? '通用时间线' : file.format === 'fcpxml' ? 'Resolve 时间线' : file.format.toUpperCase()}</dt><dd>{file.path}</dd></div>)}
          </dl>
        </details>
        {handoff.blockers.length ? <div className="davinci-handoff-list" data-tone="error"><strong>需要处理</strong>{handoff.blockers.map((item) => <span key={item}>{nleExchangeMessage(item)}</span>)}</div> : null}
        {handoff.warnings.length ? <div className="davinci-handoff-list" data-tone="warning"><strong>交换限制</strong>{handoff.warnings.map((item) => <span key={item}>{nleExchangeMessage(item)}</span>)}</div> : null}
      </section> : null}

      {validationError ? <div className="davinci-handoff-error" role="alert"><UserError error={validationError} context="校验精剪包" compact /></div> : validation?.state === 'ready' && !dirty && !actions.stale ? <div className="davinci-handoff-note" role="status"><CheckCircle2 size={13} /><span>精剪包上次校验通过</span></div> : null}

      {sendError ? <div className="davinci-handoff-error" role="alert"><UserError error={sendError} context="发送到 DaVinci Resolve" compact /></div> : null}
      {sendResult ? <section className="davinci-send-result" data-state={sendResult.state} aria-label="DaVinci 发送结果">
        <strong>{sendResult.state === 'ready' ? 'Resolve 项目已创建' : sendResult.state === 'existing' ? 'Resolve 项目已存在' : '发送未完成'}</strong>
        <span>{sendResult.message}</span>
        <dl><dt>项目</dt><dd>{sendResult.project_name}</dd><dt>时间线</dt><dd>{sendResult.timeline_name || '未创建'}</dd><dt>媒体</dt><dd>{sendResult.imported_media_count}</dd></dl>
        {sendResult.error_detail ? <small>{sendResult.error_detail}</small> : null}
      </section> : null}

      {canRender ? <section className="davinci-render-result" data-state={renderResult?.state || (renderBusy ? 'rendering' : 'idle')} aria-label="DaVinci 渲染与回收">
        <div className="davinci-render-head"><div><strong>{renderBusy ? 'Resolve 正在渲染' : renderResult?.state === 'ready' ? 'Resolve 渲染完成' : renderResult?.state === 'blocked' ? '渲染未完成' : '准备渲染'}</strong><span>{renderBusy ? `${renderProgress.status || '渲染中'} · ${renderProgress.percent}%` : renderResult?.message || renderDescription}</span></div><div className="davinci-render-actions">{renderBusy ? <button type="button" className="btn" data-testid="davinci-render-cancel" disabled={renderCancelBusy} onClick={() => void cancelRender()}>{renderCancelBusy ? <LoaderCircle size={12} className="animate-spin" /> : <Square size={11} />}{renderCancelBusy ? '正在停止…' : '停止渲染'}</button> : <button type="button" className="btn btn-primary" data-testid="davinci-render-start" disabled={!renderSpecification || !actions.render || renderResult?.state === 'ready'} onClick={() => void render()}>{renderResult?.state === 'ready' ? <Film size={12} /> : <Film size={12} />}{renderResult?.state === 'ready' ? '已渲染' : renderResult?.state === 'blocked' ? '重新渲染' : '开始渲染'}</button>}</div></div>
        {renderBusy ? <div className="davinci-render-progress" role="progressbar" aria-valuemin={0} aria-valuemax={100} aria-valuenow={renderProgress.percent}><i style={{width: `${Math.max(2, renderProgress.percent)}%`}} /></div> : null}
        {renderResult?.state === 'ready' ? <div className="davinci-render-output"><span>输出</span><code>{renderResult.output_path}</code>{artifact ? <><span>成片资产</span><code>{artifact.artifact_id}</code></> : reclaimError ? <UserError error={reclaimError} context="登记渲染产物" compact /> : <span>正在登记成片资产…</span>}</div> : null}
        {renderError ? <UserError error={renderError} context="Resolve 渲染" compact /> : null}
        {renderResult?.state === 'blocked' ? <UserError error={renderResult.error_detail || renderResult.message} context="Resolve 渲染" compact /> : null}
        {artifact ? <div className="davinci-adopt-row"><label><Library size={12} /><select className="field" aria-label="选择渲染产物媒体库" disabled={interactionBusy} value={libraryID} onChange={(event) => setLibraryID(event.target.value)}>{libraries.length ? libraries.map((item) => <option key={item.id} value={item.id}>{item.name}</option>) : <option value="">没有可写资源库</option>}</select></label><button type="button" className="btn" data-testid="davinci-adopt-library" disabled={!actions.adopt} onClick={() => void adoptToLibrary()}>{adoptBusy ? <LoaderCircle size={12} className="animate-spin" /> : <UploadCloud size={12} />}{adoptBusy ? '正在采纳…' : '采纳到媒体库'}</button>{adoptMessage ? <span role="status" aria-live="polite">{adoptMessage}</span> : null}</div> : null}
      </section> : null}

      {canRender ? <section className="davinci-qa-result" data-state={qaResult?.state || (qaBusy ? 'busy' : 'idle')} aria-label="Resolve 时间线画面检查">
        <div className="davinci-render-head"><div><strong>{qaBusy ? '正在采集画面检查' : qaResult?.state === 'ready' ? '画面检查证据已保存' : '检查 Resolve 画面'}</strong><span>{qaBusy ? '读取时间线缩略图、当前帧和调色信息…' : qaResult?.state === 'ready' ? '第 ' + qaResult.timeline_revision + ' 版 · ' + qaNodeCount + ' 个调色节点 · ' + (qaColorSpace || '项目色彩管理') : '保存可视画面证据，便于交付前核对构图、曝光和调色。'}</span></div><button type="button" className="btn" data-testid="davinci-qa-capture" disabled={!actions.qa || qaResult?.state === 'ready'} onClick={() => void captureQA()}>{qaBusy ? <LoaderCircle size={12} className="animate-spin" /> : <ScanSearch size={12} />}{qaBusy ? '正在采集…' : qaResult?.state === 'ready' ? '已采集' : '采集画面证据'}</button></div>
        {qaError ? <UserError error={qaError} context="Resolve 画面检查" compact /> : null}
        {qaResult?.state === 'ready' ? <>
          <div className="davinci-qa-frames">
            <figure><img src={qaResult.thumbnails_data_url} alt="Resolve 时间线四个关键位置缩略图" /><figcaption>时间线缩略图</figcaption></figure>
            <figure><img src={qaResult.frame_data_url} alt="Resolve 当前时间线帧" /><figcaption>当前帧</figcaption></figure>
          </div>
          <details className="davinci-handoff-details davinci-qa-details">
            <summary>检查记录与完整性</summary>
            <div className="davinci-qa-report"><span>记录文件</span><code>{qaResult.report_path}</code><span>记录指纹</span><code>{qaResult.report_sha256}</code></div>
          </details>
        </> : null}
      </section> : null}

      {canRender ? <section className="davinci-roundtrip-result" data-state={roundtripResult?.state || (roundtripBusy ? 'busy' : 'idle')} aria-label="Resolve 时间线回导">
        <div className="davinci-render-head"><div><strong>{roundtripBusy ? '正在回导 Resolve 修改' : roundtripResult?.state === 'ready' ? '已回导为新版本' : '回导 Resolve 修改'}</strong><span>{roundtripBusy ? '导出通用时间线并校验基础结构…' : roundtripResult?.state === 'ready' ? '第 ' + roundtripResult.revision + ' 版 · ' + roundtripResult.clip_count + ' 片段 · ' + roundtripResult.marker_count + ' 个标记' : '在 Resolve 完成修改后，导出通用时间线并创建新的创作台版本。'}</span></div><button type="button" className="btn" data-testid="davinci-roundtrip-import" disabled={!actions.roundtrip || roundtripResult?.state === 'ready'} onClick={() => void roundtrip()}>{roundtripBusy ? <LoaderCircle size={12} className="animate-spin" /> : <RefreshCw size={12} />}{roundtripBusy ? '正在回导…' : roundtripResult?.state === 'ready' ? '已回导' : '回导 Resolve 修改'}</button></div>
        {roundtripError ? <UserError error={roundtripError} context="Resolve 时间线回导" compact /> : null}
        {roundtripResult?.state === 'blocked' ? <UserError error={roundtripResult.message} context="Resolve 时间线回导" compact /> : null}
        {roundtripResult?.state === 'ready' && roundtripResult.warnings.length ? <div className="davinci-handoff-list" data-tone="warning"><strong>回导限制</strong>{roundtripResult.warnings.map((item) => <span key={item}>{nleExchangeMessage(item)}</span>)}</div> : null}
      </section> : null}

      <footer className="davinci-handoff-actions">
        <span>{interactionBusy ? (renderBusy ? 'Resolve 正在渲染，可随时停止。' : '操作进行中，请稍候。') : dirty ? '先保存时间线，再准备精剪包。' : actions.stale ? '时间线已更新，请重新准备精剪包。' : validationError ? '精剪包校验未通过，请处理问题或重新准备。' : handoff?.state === 'ready' && !probe?.running ? '精剪包已准备。请启动 Resolve 后点击重新检测，再发送。' : sendResult?.state === 'ready' ? 'Resolve 项目已就绪，可开始渲染与回收。' : sendResult?.state === 'existing' ? 'Resolve 项目已存在，可继续渲染、检查与回导。' : handoff?.state === 'ready' ? '准备完成，下一步发送到 Resolve。' : probe?.running ? '生成精剪包后可发送到 Resolve。' : probe ? 'Resolve 未运行，可离线生成精剪包；发送与渲染需 Resolve 在线。' : '可先离线生成精剪包；发送与渲染需 Resolve 在线。'}</span>
        <div className="davinci-handoff-action-buttons">
          <button type="button" className="btn" data-testid="davinci-prepare-handoff" disabled={!actions.prepare} onClick={() => void prepare()}>{prepareBusy ? <LoaderCircle size={12} className="animate-spin" /> : <Film size={12} />}{prepareBusy ? '正在准备…' : handoff ? '重新准备' : '准备精剪包'}</button>
          {handoff?.state === 'ready' ? <button type="button" className="btn" data-testid="davinci-validate-handoff" disabled={!actions.validate} onClick={() => void validatePackage()}>{validationBusy ? <LoaderCircle size={12} className="animate-spin" /> : <ScanSearch size={12} />}{validationBusy ? '正在校验…' : '校验精剪包'}</button> : null}
          {handoff && !canRender ? <button type="button" className="btn btn-primary" data-testid="davinci-send-resolve" disabled={!actions.send} onClick={() => void sendToResolve()}>{sendBusy ? <LoaderCircle size={12} className="animate-spin" /> : <ExternalLink size={12} />}{sendBusy ? '正在发送…' : '发送到 Resolve'}</button> : null}
        </div>
      </footer>
    </div>
  </div>;
}
