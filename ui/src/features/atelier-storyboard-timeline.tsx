import {auditStoryboardOrder} from '../utils/storyboard-order-audit';
import {useEffect, useMemo, useState} from 'react';
import type {CSSProperties} from 'react';
import {AlertCircle, ArrowRight, Clapperboard, Clock3, Film, Link2, RefreshCw, Scissors, ShieldCheck, Sparkles, Unlink} from 'lucide-react';
import {callCapability} from '../api/capability';
import {sameCreativeObject, type CreativeObjectRef} from './cross-view-selection';
import {ReviewFrame, framePathFor, reviewVideoPath, sceneLookup, beatLookup, reviewRiskSummary, reviewShotCopy, reviewPrompt} from '../utils/atelier-review';
import {retryCapacity} from '../utils/capability-retry';
import type {ProjectDetail} from '../types';

const asArray = (value: any): any[] => Array.isArray(value) ? value : [];
const asRecord = (value: any): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value : {};
const asText = (value: any): string => value === null || value === undefined ? '' : String(value);

function seconds(value: any): number {
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? number : 0;
}

function formatSeconds(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return '0s';
  return value >= 60 ? `${Math.floor(value / 60)}m ${(value % 60).toFixed(1)}s` : `${value.toFixed(value % 1 ? 1 : 0)}s`;
}

function formatBytes(value: any): string {
  const bytes = Number(value);
  if (!Number.isFinite(bytes) || bytes <= 0) return '';
  if (bytes >= 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  if (bytes >= 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${bytes} B`;
}

function qualitySummary(artifact: Record<string, any>): {label: string; state: string; detail: string} {
  const report = asRecord(artifact.quality_report);
  const checks = asArray(report.checks);
  const warnings = asArray(report.warnings);
  const warningCheck = checks.find((check) => /warn|warning/iu.test(asText(check?.status)));
  const finding = asArray(report.findings)[0];
  const detail = asText(warnings[0]) || asText(warningCheck?.detail) || asText(finding?.message);
  const status = asText(artifact.quality_status).toLowerCase();
  if (status.includes('warn') || warnings.length || warningCheck) return {label: '有质量提醒', state: 'warning', detail};
  if (status.includes('fail') || report.ok === false) return {label: '检查未通过', state: 'failed', detail};
  if (status === 'passed' || status === 'ok' || report.ok === true) return {label: '检查通过', state: 'passed', detail};
  return {label: '尚未检查', state: 'missing', detail};
}

function selectedTake(shot: Record<string, any>): Record<string, any> | null {
  const takes = asArray(shot.takes);
  const selectedID = asText(shot.selected_take_id);
  return (selectedID ? takes.find((take) => asText(take?.id) === selectedID) : null)
    ?? takes.find((take) => asText(take?.status) === 'selected')
    ?? null;
}

function shotMediaCount(shot: Record<string, any>): number {
  const refs = asArray(shot.asset_refs).map(asText).filter(Boolean);
  const takes = asArray(shot.takes).map((take) => asText(take?.path)).filter(Boolean);
  const sourceAssets = asArray(shot.source_asset_ids).map(asText).filter(Boolean);
  return new Set([...refs, ...takes, ...sourceAssets]).size;
}

function takeLabel(shot: Record<string, any>): string {
  if (asText(shot.selected_source_asset_id)) return '时间线用来源素材';
  const take = selectedTake(shot);
  if (take) return '已采用版本';
  const count = asArray(shot.takes).length;
  return count ? `${count} 个候选版本` : asArray(shot.source_asset_ids).length ? '来源素材已关联' : '待生成画面';
}

function shotLabel(shot: Record<string, any>, index: number): string {
  return asText(shot.title || shot.shot || shot.visual || shot.description || shot.action) || `镜头 ${index + 1}`;
}

function continuityLabel(shot: Record<string, any>, index: number): {label: string; state: string} {
  const relation = asRecord(shot.continuity);
  const review = asRecord(shot.continuity_review);
  const status = asText(review.status || relation.review_status).toLowerCase();
  const labels: Record<string, string> = {
    approved: '记录为通过',
    waived: '风险已接受',
    retake: '需要重拍',
    stale: '复核已失效',
    pending: '待复核',
  };
  if (labels[status]) return {label: labels[status], state: status};
  if (asText(review.previous_shot_id || relation.previous_shot_id)) return {label: '待复核', state: 'pending'};
  return index === 0
    ? {label: '首镜', state: 'neutral'}
    : {label: '连续性未登记', state: 'missing'};
}

function anchorLabel(shot: Record<string, any>): {label: string; state: string} | null {
  const lock = asRecord(shot.continuity_lock);
  if (!Object.keys(lock).length) return null;
  if (!asText(lock.anchor_ref)) {
    return asArray(lock.character_states).length
      ? {label: '未设身份锚点', state: 'missing'}
      : null;
  }
  return lock.locked === true && asText(lock.anchor_status) === 'approved'
    ? {label: '身份锚点已确认', state: 'approved'}
    : {label: '身份锚点待复核', state: 'pending'};
}

function shotTimelineKey(value: any): string {
  return asText(value).toLowerCase().replace(/[^a-z0-9_-]/gu, '-').replace(/^-+|-+$/g, '').slice(-32) || 'media';
}

function clipForShot(clips: any[], shot: Record<string, any>): Record<string, any> | null {
  const shotID = shotTimelineKey(shot.id);
  return clips.find((clip) => asText(clip.id) === `creative-${shotID}` || asText(clip.media_id).startsWith(`take-${shotID}-`)) ?? null;
}

function shotForClip(clip: Record<string, any>, shots: any[]): Record<string, any> | null {
  return shots.find((shot) => {
    const shotID = shotTimelineKey(shot?.id);
    return asText(clip.id) === `creative-${shotID}` || asText(clip.media_id).startsWith(`take-${shotID}-`);
  }) ?? null;
}

function beatLabel(beat: Record<string, any>, index: number): string {
  return asText(beat.purpose || beat.title || beat.label).trim() || `第${index + 1}拍`;
}

function beatCopy(beat: Record<string, any>): string {
  return asText(beat.narration || beat.on_screen_text || beat.visual_intent).trim();
}

export function AtelierStoryboardTimelineView({
  creativeSnapshot,
  workspaceRoot,
  selectedBeatId = '',
  busy = false,
  layoutDirty = false,
  onOpenShot,
  onOpenTimeline,
  onOpenScript,
  onAssembleTimeline,
  onCreativeChange,
  selectedObject,
  onSelectObject,
}: {
  creativeSnapshot?: Record<string, any> | null;
  workspaceRoot?: string;
  selectedBeatId?: string;
  busy?: boolean;
  layoutDirty?: boolean;
  onOpenShot?: (shotID: string) => void;
  onOpenScript?: () => void;
  onOpenTimeline?: () => void;
  onAssembleTimeline?: () => Promise<boolean | void> | boolean | void;
  onCreativeChange?: (creative: Record<string, any>) => void;
  selectedObject?: CreativeObjectRef | null;
  onSelectObject?: (object: CreativeObjectRef | null) => void;
}) {
  const [timeline, setTimeline] = useState<Record<string, any> | null>(null);
  const [loadState, setLoadState] = useState<'loading' | 'ready' | 'missing' | 'error'>('loading');
  const [error, setError] = useState('');
  const [projectDetail, setProjectDetail] = useState<ProjectDetail | null>(null);
  const [projectLoadState, setProjectLoadState] = useState<'loading' | 'ready' | 'missing' | 'error'>('loading');
  const [loadedKey, setLoadedKey] = useState('');
  const [projectLoadedKey, setProjectLoadedKey] = useState('');
  const [sourceObjects, setSourceObjects] = useState<Record<string, any> | null>(null);
  const [sourceLoadState, setSourceLoadState] = useState<'loading' | 'ready' | 'error'>('loading');
  const [sourceLoadedKey, setSourceLoadedKey] = useState('');
  const [reloadToken, setReloadToken] = useState(0);
  const [assembling, setAssembling] = useState(false);
  const [qaBusy, setQaBusy] = useState(false);
  const [qaError, setQaError] = useState('');
  const [qaNotice, setQaNotice] = useState('');
  const [selectedSourceShotID, setSelectedSourceShotID] = useState('');
  const [sourceAction, setSourceAction] = useState<{key: string; state: 'busy' | 'error' | 'ready'; action: 'attach' | 'detach'; message: string} | null>(null);
  const creativeID = asText(creativeSnapshot?.id);
  const projectID = asText(asRecord(creativeSnapshot?.links).project_id);
  const creativeRevision = Number(creativeSnapshot?.revision) || 0;
  const requestKey = JSON.stringify([workspaceRoot || '', projectID, creativeRevision, reloadToken]);
  const sourceRequestKey = JSON.stringify([workspaceRoot || '', creativeID, creativeRevision, reloadToken]);
  const shots = useMemo(() => asArray(asRecord(creativeSnapshot?.storyboard).shots), [creativeSnapshot]);
  const selectedShotID = selectedObject?.type === 'shot' ? selectedObject.id : '';
  const selectedSceneID = selectedObject?.type === 'scene' ? selectedObject.id : '';
  function openShot(shot: Record<string, any>) {
    const shotID = asText(shot?.id);
    if (!shotID) return;
    onSelectObject?.({type: 'shot', id: shotID, creativeId: creativeID || undefined});
    onOpenShot?.(shotID);
  }
  useEffect(() => {
    if (!selectedShotID) return;
    const timer = window.setTimeout(() => document.querySelector(`[data-shot-id="${selectedShotID}"]`)?.scrollIntoView({block: 'center', behavior: 'smooth'}), 80);
    return () => window.clearTimeout(timer);
  }, [selectedShotID]);

  useEffect(() => {
    if (!shots.some((shot) => asText(shot?.id) === selectedSourceShotID)) {
      setSelectedSourceShotID(asText(shots[0]?.id));
    }
  }, [shots, selectedSourceShotID]);

  useEffect(() => {
    let active = true;
    if (!workspaceRoot || !projectID) {
      setProjectDetail(null);
      setProjectLoadState('missing');
      setProjectLoadedKey(requestKey);
      return () => { active = false; };
    }
    setProjectDetail(null);
    setProjectLoadState('loading');
    retryCapacity(
      () => callCapability<ProjectDetail>('media.workbench.project.get', {workspace_root: workspaceRoot, project_id: projectID}),
      () => active,
    ).then((result) => {
      if (!active) return;
      if (result?.project) {
        setProjectDetail(result);
        setProjectLoadState('ready');
      } else {
        setProjectDetail(null);
        setProjectLoadState('missing');
      }
      setProjectLoadedKey(requestKey);
    }).catch(() => {
      if (!active) return;
      setProjectDetail(null);
      setProjectLoadState('error');
      setProjectLoadedKey(requestKey);
    });
    return () => { active = false; };
  }, [workspaceRoot, projectID, creativeRevision, reloadToken, requestKey]);

  useEffect(() => {
    let active = true;
    if (!workspaceRoot || !creativeID) {
      setSourceObjects(null);
      setSourceLoadState('ready');
      setSourceLoadedKey(sourceRequestKey);
      return () => { active = false; };
    }
    setSourceObjects(null);
    setSourceLoadState('loading');
    retryCapacity(
      () => callCapability<any>('media.workbench.atelier.canvas.get', {workspace_root: workspaceRoot, creative_id: creativeID}),
      () => active,
    ).then((result) => {
      if (!active) return;
      setSourceObjects(asRecord(result?.objects));
      setSourceLoadState('ready');
      setSourceLoadedKey(sourceRequestKey);
    }).catch(() => {
      if (!active) return;
      setSourceObjects(null);
      setSourceLoadState('error');
      setSourceLoadedKey(sourceRequestKey);
    });
    return () => { active = false; };
  }, [workspaceRoot, creativeID, creativeRevision, reloadToken, sourceRequestKey]);

  useEffect(() => {
    let active = true;
    if (!workspaceRoot || !projectID) {
      setTimeline(null);
      setError('');
      setLoadState('missing');
      setLoadedKey(requestKey);
      return () => { active = false; };
    }
    setLoadState('loading');
    setError('');
    setTimeline(null);
    retryCapacity(
      () => callCapability<any>('media.workbench.timeline.get', {workspace_root: workspaceRoot, project_id: projectID}),
      () => active,
    ).then((result) => {
      if (!active) return;
      if (result?.state === 'ready' && result.timeline) {
        setTimeline(result.timeline);
        setLoadState('ready');
      } else {
        setTimeline(null);
        setLoadState('missing');
      }
      setLoadedKey(requestKey);
    }).catch((reason) => {
      if (!active) return;
      setTimeline(null);
      setError(reason instanceof Error ? reason.message : String(reason));
      setLoadState('error');
      setLoadedKey(requestKey);
    });
    return () => { active = false; };
  }, [workspaceRoot, projectID, creativeRevision, reloadToken, requestKey]);

  const currentRequest = loadedKey === requestKey;
  const visibleTimeline = currentRequest ? timeline : null;
  const visibleLoadState = currentRequest ? loadState : 'loading';
  const visibleError = currentRequest ? error : '';
  const currentProjectRequest = projectLoadedKey === requestKey;
  const visibleProject = currentProjectRequest ? projectDetail : null;
  const visibleProjectLoadState = currentProjectRequest ? projectLoadState : 'loading';
  const currentSourceRequest = sourceLoadedKey === sourceRequestKey;
  const visibleSourceLoadState = currentSourceRequest ? sourceLoadState : 'loading';
  const visibleSourceObjects = currentSourceRequest ? sourceObjects : null;
  const fps = Number(asRecord(visibleTimeline?.timebase).num) / Math.max(1, Number(asRecord(visibleTimeline?.timebase).den) || 1) || 30;
  const clips = useMemo(() => asArray(visibleTimeline?.tracks)
    .filter((track) => asText(track?.kind) === 'video' && !track?.muted)
    .flatMap((track) => asArray(track?.clips))
    .sort((left, right) => Number(left?.start_frame || 0) - Number(right?.start_frame || 0)), [visibleTimeline]);
  const scriptBeats = asArray(asRecord(creativeSnapshot?.script).beats);
  const scriptSeconds = scriptBeats.reduce((total, beat) => total + seconds(beat?.duration_seconds), 0);
  const scriptDurationKnown = scriptBeats.length > 0 && scriptBeats.every((beat) => seconds(beat?.duration_seconds) > 0);
  const beatLanes = useMemo(() => {
    let cursor = 0;
    return scriptBeats.map((beat, index) => {
      const duration = seconds(beat?.duration_seconds);
      const item = {beat: asRecord(beat), index, start: cursor, duration, end: cursor + duration};
      cursor += duration;
      return item;
    });
  }, [scriptBeats]);
  const plannedSeconds = shots.reduce((total, shot) => total + seconds(shot?.duration_seconds), 0);
  const requestedSeconds = seconds(asRecord(creativeSnapshot?.brief).duration_seconds) || seconds(asRecord(creativeSnapshot?.production).duration_seconds);
  const shotDurationsKnown = shots.length > 0 && shots.every((shot) => seconds(shot?.duration_seconds) > 0);
  const durationGap = scriptSeconds - plannedSeconds;
  const showDurationGap = scriptDurationKnown && shotDurationsKnown && Math.abs(durationGap) >= 0.5;
  const timelineSeconds = visibleTimeline ? Number(visibleTimeline.duration_frames || 0) / fps : 0;
  const timelineGap = timelineSeconds - plannedSeconds;
  const timelineRevision = Number(visibleTimeline?.revision) || 0;
  const showTimelineGap = shotDurationsKnown && Boolean(visibleTimeline) && Math.abs(timelineGap) >= 0.5;
  const timebaseLabel = visibleTimeline ? `${asRecord(visibleTimeline.timebase).num || 30}/${asRecord(visibleTimeline.timebase).den || 1} fps` : visibleLoadState === 'loading' ? '读取中' : '尚未生成';
  const tracks = useMemo(() => asArray(visibleTimeline?.tracks), [visibleTimeline]);
  const stale = Boolean(asRecord(creativeSnapshot?.production).timeline_stale);
  const project = asRecord(visibleProject?.project);
  const sourceCreativeID = asText(project.source_creative_id);
  const sourceCreativeRevision = Number(project.source_creative_revision) || 0;
  const sourceVersionState = !sourceCreativeID || !sourceCreativeRevision
    ? 'missing'
    : sourceCreativeID !== creativeID
      ? 'mismatch'
      : sourceCreativeRevision === creativeRevision
        ? 'current'
        : 'stale';
  const sourceVersionLabel = sourceVersionState === 'current'
    ? `项目基于当前创作稿第 ${creativeRevision} 版`
    : sourceVersionState === 'stale'
      ? `项目基于第 ${sourceCreativeRevision} 版；当前创作稿第 ${creativeRevision} 版`
      : sourceVersionState === 'mismatch'
        ? '项目关联了另一份创作稿'
        : '项目未记录来源创作稿版本';
  const projectArtifacts = asArray(visibleProject?.artifacts);
  const latestVideo = asRecord(projectArtifacts.find((artifact) => asText(artifact?.kind).toLowerCase() === 'video/mp4' && (artifact?.quality_status || artifact?.quality_report)) ?? visibleProject?.latest_video);
  const latestQuality = Object.keys(latestVideo).length ? qualitySummary(latestVideo) : null;
  const sceneNames = useMemo(() => sceneLookup(creativeSnapshot), [creativeSnapshot]);
  const beatNames = useMemo(() => beatLookup(creativeSnapshot), [creativeSnapshot]);
  const orderAudit = useMemo(() => auditStoryboardOrder(scriptBeats, shots), [scriptBeats, shots]);
  const reviewRows = useMemo(() => shots.map((shot, index) => ({shot, index, scene: asText(shot.scene_id), beat: asText(shot.beat_id), take: selectedTake(shot), continuity: continuityLabel(shot, index), anchor: anchorLabel(shot)})), [shots]);
  const sourceEntries = Object.entries(asRecord(visibleSourceObjects))
    .filter(([key, value]) => key.startsWith('source_manifest:') && Object.keys(asRecord(value)).length > 0)
    .map(([key, value]) => ({key, source: asRecord(value)}));
  const attachedShotCount = shots.filter((shot) => shotMediaCount(shot) > 0).length;
  const creativeAssets = asArray(asRecord(creativeSnapshot?.assets).items);
  const sourceAssetIDs = new Set(creativeAssets.map((asset) => asText(asset?.id)).filter(Boolean));
  const selectedMediaShotCount = shots.filter((shot) => Boolean(selectedTake(shot) || (asText(shot?.selected_source_asset_id) && sourceAssetIDs.has(asText(shot.selected_source_asset_id))))).length;
  const selectedVideoTakeShots = shots.filter((shot) => {
    const take = selectedTake(shot);
    const path = asText(take?.path).toLowerCase();
    return asText(take?.kind) === 'video' || /\.(mp4|webm|mov|m4v)$/u.test(path);
  });
  const selectedSourceAssetID = asText(shots.find((shot) => asText(shot?.id) === selectedSourceShotID)?.selected_source_asset_id);
  const selectedSourceAsset = creativeAssets.find((asset) => asText(asset?.id) === selectedSourceAssetID);
  const selectedSourceManifestRef = asText(selectedSourceAsset?.source_manifest_ref);

  async function assemble() {
    if (!onAssembleTimeline || assembling || busy) return;
    setAssembling(true);
    setError('');
    try {
      const assembled = await onAssembleTimeline();
      if (assembled === false) return;
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
      setLoadState('error');
    } finally {
      setAssembling(false);
    }
  }

  async function checkSelectedTakes() {
    if (!workspaceRoot || !creativeID || qaBusy || busy || layoutDirty) return;
    setQaBusy(true);
    setQaError('');
    setQaNotice('');
    try {
      const result = await callCapability<any>('media.workbench.shot.qa-batch', {
        workspace_root: workspaceRoot,
        creative_id: creativeID,
        expected_updated_at: asText(creativeSnapshot?.updated_at),
        shot_ids: selectedVideoTakeShots.map((shot) => asText(shot?.id)).filter(Boolean),
      });
      if (result?.creative) onCreativeChange?.(result.creative);
      const blockers = asArray(result?.blockers);
      if (asText(result?.state) !== 'ready' || blockers.length) {
        const messages = blockers.map((item) => asText(item?.message || item?.code)).filter(Boolean);
        throw new Error(messages[0] || '部分镜头没有通过检查，请查看分镜检查器后重试。');
      }
      setQaNotice(`已检查 ${Number(result?.checked_count) || selectedVideoTakeShots.length} 个已采用镜头，可以生成或更新时间轴。`);
    } catch (reason) {
      setQaError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setQaBusy(false);
    }
  }

  async function updateSourceLink(source: Record<string, any>, action: 'attach' | 'detach') {
    if (!workspaceRoot || !creativeID || !selectedSourceShotID || busy || layoutDirty) return;
    const sourceRef = asText(source.source_manifest_ref).trim();
    const key = `${sourceRef}:${selectedSourceShotID}`;
    setSourceAction({key, state: 'busy', action, message: ''});
    try {
      const result = await callCapability<any>('media.workbench.shot.source.link', {
        workspace_root: workspaceRoot,
        creative_id: creativeID,
        creative_revision: creativeRevision,
        shot_id: selectedSourceShotID,
        source_manifest_ref: sourceRef,
        source_action: action,
      });
      if (!['attached', 'detached', 'unchanged'].includes(asText(result?.state))) {
        throw new Error(asText(result?.message) || '素材关联没有完成。');
      }
      if (result.creative) onCreativeChange?.(result.creative);
      setSourceAction({key, state: 'ready', action, message: action === 'attach' ? '已加入镜头与剪辑时间线' : '已从镜头移除'});
    } catch (reason) {
      setSourceAction({key, state: 'error', action, message: reason instanceof Error ? reason.message : String(reason)});
    }
  }

  return (
    <section className="atelier-storyboard-timeline" data-state={visibleLoadState} aria-label="分镜与时间线">
      <header className="atelier-storyboard-timeline-header">
        <div className="atelier-storyboard-timeline-heading">
          <div className="atelier-storyboard-timeline-kicker"><Clapperboard size={12} />分镜 / 时间线</div>
          <strong>镜头顺序与剪辑进度</strong>
          <p>分镜顺序来自当前创作稿；时间轴、轨道和时长来自视频项目。</p>
          {orderAudit.state === 'mismatch' ? <div className="atelier-storyboard-order-warning" role="alert"><AlertCircle size={13} /><span><strong>{orderAudit.message}</strong>{orderAudit.firstIssue ? <small>{orderAudit.firstIssue.message}</small> : null}<small>画布只提示，不会自动调整镜头；请到“分镜”排序并保存。</small></span></div> : null}
        </div>
        <div className="atelier-storyboard-timeline-actions">
          <span className="badge">{shots.length} 个镜头</span>
          {visibleTimeline ? <span className="badge">时间轴 r{timelineRevision}</span> : null}
          {selectedVideoTakeShots.length ? <button type="button" className="btn" onClick={() => void checkSelectedTakes()} disabled={qaBusy || busy || layoutDirty || !workspaceRoot || !creativeID} title="重新核对已采用视频的文件摘要与画面质量；不会调用生成服务">{qaBusy ? <RefreshCw size={11} className="animate-spin" /> : <ShieldCheck size={11} />}{qaBusy ? '正在检查镜头…' : `检查已采用镜头 ${selectedVideoTakeShots.length}`}</button> : null}
          {projectID && onOpenTimeline ? <button type="button" className="btn" onClick={onOpenTimeline}><Scissors size={11} />打开剪辑</button> : null}
        </div>
      </header>

      {qaError ? <div className="flex items-start gap-2 rounded-md border px-3 py-2 text-[10.5px] leading-4" role="alert" style={{borderColor: 'rgba(240,190,90,.35)', background: 'rgba(240,190,90,.08)', color: 'var(--warn)'}}><AlertCircle size={13} className="mt-0.5 shrink-0" /><span className="flex-1">{qaError}</span><button type="button" className="btn" onClick={() => void checkSelectedTakes()} disabled={qaBusy || busy || layoutDirty}>重试检查</button></div> : null}
      {qaNotice ? <div className="flex items-center gap-2 rounded-md border px-3 py-2 text-[10.5px]" role="status" style={{borderColor: 'rgba(70,180,130,.3)', background: 'rgba(70,180,130,.07)', color: 'var(--ok)'}}><ShieldCheck size={13} /><span>{qaNotice}</span></div> : null}
      <div className="atelier-storyboard-timeline-facts">
        <div><span>需求时长</span><strong>{requestedSeconds ? formatSeconds(requestedSeconds) : '—'}</strong></div>
        <div><span>脚本时长</span><strong>{scriptBeats.length ? scriptDurationKnown ? formatSeconds(scriptSeconds) : scriptSeconds ? `已定 ${formatSeconds(scriptSeconds)}` : '待定' : '—'}</strong></div>
        <div><span>分镜时长</span><strong>{formatSeconds(plannedSeconds)}</strong></div>
        <div><span>剪辑时长</span><strong>{visibleTimeline ? formatSeconds(timelineSeconds) : '—'}</strong></div>
        <div><span>帧率</span><strong>{timebaseLabel}</strong></div>
        <div><span>画幅</span><strong>{visibleTimeline ? `${visibleTimeline.canvas?.width || 0}×${visibleTimeline.canvas?.height || 0}` : '—'}</strong></div>
      </div>
      {showDurationGap ? <div className="atelier-storyboard-timeline-duration-gap" title={`脚本 ${formatSeconds(scriptSeconds)} · 分镜 ${formatSeconds(plannedSeconds)}`}><AlertCircle size={13} /><span>脚本与分镜相差 {formatSeconds(Math.abs(durationGap))}<small>脚本 {formatSeconds(scriptSeconds)} · 分镜 {formatSeconds(plannedSeconds)}</small></span></div> : null}
      {showTimelineGap ? <div className="atelier-storyboard-timeline-duration-gap" data-kind="timeline" title={`分镜 ${formatSeconds(plannedSeconds)} · 时间线 ${formatSeconds(timelineSeconds)}`}><AlertCircle size={13} /><span>分镜与时间线相差 {formatSeconds(Math.abs(timelineGap))}<small>分镜 {formatSeconds(plannedSeconds)} · 时间线 {formatSeconds(timelineSeconds)}</small></span></div> : null}
      {(showDurationGap || showTimelineGap) ? <div className="mt-2 flex flex-wrap gap-2" data-duration-review><button type="button" className="btn" onClick={onOpenScript}>核对需求与脚本</button><span className="text-[10px] self-center" style={{color: 'var(--atelier-dim)'}}>只读核对；不会自动调整时长或镜头。</span></div> : null}

      {beatLanes.length ? <section className="atelier-script-beat-strip" aria-label="脚本节拍">
        <header className="atelier-script-beat-strip-header"><strong>脚本节拍</strong><span>按创作稿累计时长 · 对照分镜与剪辑</span></header>
        <div className="atelier-script-beat-strip-scroll">
          <div className="atelier-script-beat-strip-lane" style={{'--atelier-script-duration': `${Math.max(scriptSeconds, 1)}s`} as CSSProperties}>
            {beatLanes.map(({beat, index, start, duration}) => {
              const left = scriptSeconds > 0 ? start / scriptSeconds * 100 : 0;
              const width = scriptSeconds > 0 ? Math.max(.8, duration / scriptSeconds * 100) : 100 / beatLanes.length;
              const copy = beatCopy(beat);
              return <div key={asText(beat.id) || index} className="atelier-script-beat" data-active={Boolean(selectedBeatId && asText(beat.id) === selectedBeatId)} style={{left: `${left}%`, width: `${Math.min(100 - left, width)}%`}} title={`${beatLabel(beat, index)} · ${formatSeconds(duration)}${copy ? ` · ${copy}` : ''}`}>
                <span>{String(index + 1).padStart(2, '0')}</span>
                <strong>{beatLabel(beat, index)}</strong>
                {copy ? <small>{copy}</small> : null}
              </div>;
            })}
          </div>
        </div>
        <div className="atelier-script-beat-strip-footnote"><Clock3 size={11} />脚本节拍共 {beatLanes.length} 段 · {formatSeconds(scriptSeconds)}；这里显示创作计划，实际剪辑以时间线为准。</div>
      </section> : null}

      <section className="atelier-project-lineage" data-state={visibleProjectLoadState} aria-label="项目记录">
        <header className="atelier-project-lineage-header"><strong>项目记录</strong><span>只读 · 来自视频项目</span></header>
        {visibleProjectLoadState === 'loading' ? <div className="atelier-project-lineage-state"><RefreshCw size={12} className="animate-spin" />正在读取项目记录…</div> : null}
        {visibleProjectLoadState === 'error' ? <div className="atelier-project-lineage-state is-error"><span>项目记录读取失败</span><button type="button" className="btn" onClick={() => setReloadToken((value) => value + 1)} title="重新读取项目记录"><RefreshCw size={11} /></button></div> : null}
        {visibleProjectLoadState === 'missing' ? <div className="atelier-project-lineage-state is-empty"><span>{projectID ? '视频项目记录暂不可用' : '创作稿尚未关联视频项目'}</span></div> : null}
        {visibleProjectLoadState === 'ready' ? <div className="atelier-project-lineage-grid">
          <div className="atelier-project-lineage-item" data-state={sourceVersionState}>
              <span>版本关联</span>
            <strong>创作稿 r{creativeRevision || '—'} <ArrowRight size={11} /> 项目 r{Number(project.revision) || '—'}</strong>
            <small>{sourceVersionLabel}</small>
          </div>
          <div className="atelier-project-lineage-item" data-state={visibleLoadState === 'error' ? 'error' : visibleLoadState === 'ready' ? stale ? 'stale' : 'current' : visibleLoadState === 'loading' ? 'loading' : 'missing'}>
            <span>剪辑时间线</span>
            <strong>{visibleLoadState === 'ready' ? stale ? '需要更新' : `时间轴 r${timelineRevision}` : visibleLoadState === 'error' ? '读取失败' : visibleLoadState === 'loading' ? '读取中' : '尚未生成'}</strong>
            <small>{visibleLoadState === 'ready' ? `${tracks.length} 条轨道 · ${formatSeconds(timelineSeconds)}` : visibleLoadState === 'error' ? '时间线状态未知，可重试读取' : visibleLoadState === 'missing' ? '当前项目还没有可用时间线' : '正在核对项目时间线'}</small>
          </div>
          <div className="atelier-project-lineage-item" data-state={latestQuality?.state || 'missing'}>
            <span>最新成片</span>
            {latestQuality ? <>
              <strong title={asText(latestVideo.path)}>{asText(latestVideo.kind).replace(/^video\//u, '').toUpperCase() || '视频'}{formatBytes(latestVideo.size ?? latestVideo.size_bytes ?? latestVideo.sizeBytes) ? ` · ${formatBytes(latestVideo.size ?? latestVideo.size_bytes ?? latestVideo.sizeBytes)}` : ''}</strong>
              <small className="atelier-project-lineage-qa" data-state={latestQuality.state}>{latestQuality.label}{latestQuality.detail ? ` · ${latestQuality.detail}` : ''}</small>
              <small title={asText(latestVideo.artifact_id)}>{asText(latestVideo.artifact_id).slice(0, 24) || '产物编号未登记'}</small>
            </> : <>
              <strong>暂无可用成片</strong>
              <small>项目尚未登记可读取的视频输出</small>
            </>}
          </div>
        </div> : null}
      </section>

      <section className="atelier-source-usage" data-state={visibleSourceLoadState} aria-label="素材来源与镜头使用">
        <header className="atelier-source-usage-header"><strong>素材来源与镜头使用</strong><span>来源许可 · 镜头关联</span></header>
        {visibleSourceLoadState === 'loading' ? <div className="atelier-source-usage-state"><RefreshCw size={12} className="animate-spin" />正在读取素材来源…</div> : null}
        {visibleSourceLoadState === 'error' ? <div className="atelier-source-usage-state is-error"><span>素材来源读取失败</span><button type="button" className="btn" onClick={() => setReloadToken((value) => value + 1)} title="重新读取素材来源"><RefreshCw size={11} />重试</button></div> : null}
        {visibleSourceLoadState === 'ready' ? <>
          <div className="atelier-source-usage-summary">
            <div><span>镜头素材</span><strong>{attachedShotCount}/{shots.length} 个镜头</strong></div>
            <div><span>来源台账</span><strong>{sourceEntries.length} 条</strong></div>
          </div>
          {shots.length ? <div className="atelier-source-usage-target">
            <label htmlFor="atelier-source-target-shot">关联到镜头</label>
            <select id="atelier-source-target-shot" className="field-input" value={selectedSourceShotID} disabled={busy || layoutDirty} onChange={(event) => setSelectedSourceShotID(event.target.value)}>
              {shots.map((shot, index) => <option key={asText(shot?.id) || index} value={asText(shot?.id)}>{String(index + 1).padStart(2, '0')} · {shotLabel(shot, index)}</option>)}
            </select>
            {layoutDirty ? <small>保存画布布局后可关联素材</small> : null}
          </div> : null}
          {sourceEntries.length ? <div className="atelier-source-usage-list">{sourceEntries.map(({key, source}) => {
            const commercialLabel = source.commercial_use === true ? '商用允许' : source.commercial_use === false ? '商用禁止' : '商用未确认';
            const linkedShots = asArray(source.usage_shot_ids).map(asText).filter((id) => shots.some((shot) => asText(shot?.id) === id));
            const selectedLinked = linkedShots.includes(selectedSourceShotID);
            const selectedForTimeline = selectedLinked && selectedSourceManifestRef === asText(source.source_manifest_ref);
            const sourceKind = asText(source.kind);
            const sourceMediaReady = asText(asRecord(source.media).state) === 'ready';
            const canLinkToShot = ['image', 'video'].includes(sourceKind) && sourceMediaReady && shots.length > 0;
            const actionKey = `${asText(source.source_manifest_ref)}:${selectedSourceShotID}`;
            const currentAction = sourceAction?.key === actionKey ? sourceAction : null;
            const needsRightsReview = ['unknown', 'restricted', 'declared'].includes(asText(source.rights_status)) || source.commercial_use !== true;
            return <div key={key} className="atelier-source-usage-item" data-source-state={asText(source.state) || 'missing'}>
              <strong>{asText(source.label) || asText(source.source_manifest_ref)}</strong>
              <small>{[asText(source.kind_label), asText(source.state_label), asText(source.license) || '许可未登记', commercialLabel].filter(Boolean).join(' · ')}</small>
              <small>{linkedShots.length ? `已用于 ${linkedShots.length} 个镜头` : '尚未关联镜头'}{asText(source.usage_purpose) ? ` · ${asText(source.usage_purpose)}` : ''}</small>
              {selectedForTimeline ? <small role="status">当前镜头剪辑将使用这份来源素材</small> : null}
              {needsRightsReview ? <small className="atelier-source-usage-rights-warning">可加入本地剪辑草稿；交付前核对使用许可</small> : null}
              {canLinkToShot ? <div className="atelier-source-usage-item-actions">
                <button type="button" className="btn" disabled={busy || layoutDirty || currentAction?.state === 'busy'} onClick={() => void updateSourceLink(source, selectedLinked ? 'detach' : 'attach')} title={layoutDirty ? '先保存画布布局' : selectedLinked ? '从当前镜头移除来源素材' : '将来源素材用于当前镜头和时间线'}>
                  {currentAction?.state === 'busy' ? <RefreshCw size={11} className="animate-spin" /> : selectedLinked ? <Unlink size={11} /> : <Link2 size={11} />}
                  {currentAction?.state === 'error' ? selectedLinked ? '重试移除' : '重试关联' : selectedLinked ? '移除关联' : '用于此镜头'}
                </button>
                {currentAction?.state === 'error' ? <small role="alert">{currentAction.message}</small> : null}
                {currentAction?.state === 'ready' ? <small role="status">{currentAction.message}</small> : null}
              </div> : <small>{['image', 'video'].includes(sourceKind) ? '素材文件暂不可用' : '该素材类型不适用于镜头画面'}</small>}
            </div>;
          })}</div> : <div className="atelier-source-usage-state is-empty">当前创作稿没有登记来源素材。</div>}
        </> : null}
      </section>

      {visibleLoadState === 'loading' ? <div className="atelier-storyboard-timeline-state"><RefreshCw size={14} className="animate-spin" /><span>正在读取时间轴…</span></div> : null}

      {visibleLoadState === 'error' ? <div className="atelier-storyboard-timeline-state is-error"><AlertCircle size={15} /><div><strong>时间轴读取失败</strong><span>{visibleError || '暂时无法读取视频项目的时间轴。'}</span></div><button type="button" className="btn" onClick={() => setReloadToken((value) => value + 1)}><RefreshCw size={11} />重试</button></div> : null}

      {visibleLoadState === 'missing' ? <div className="atelier-storyboard-timeline-state is-empty"><Clock3 size={16} /><div><strong>{projectID ? '还没有剪辑时间轴' : '创作稿还没有关联视频项目'}</strong><span>{!projectID ? '完成视频项目后，时间轴会在这里显示。' : !shots.length ? '先补充分镜，再安排剪辑顺序。' : !selectedMediaShotCount ? '先采用生成版本或为镜头选用来源素材，再生成剪辑时间轴。' : '可按镜头当前选用的素材生成剪辑时间轴。'}</span></div>{projectID && onAssembleTimeline ? <button type="button" className="btn btn-primary" disabled={assembling || busy || !shots.length || !selectedMediaShotCount} onClick={() => void assemble()} title={!selectedMediaShotCount ? '先采用生成版本或选用来源素材' : '按镜头当前选用的素材生成时间轴'}>{assembling ? <RefreshCw size={11} className="animate-spin" /> : <Sparkles size={11} />}按已选素材生成</button> : null}</div> : null}

      {visibleLoadState === 'ready' ? <>
        <div className="atelier-storyboard-timeline-strip-wrap">
          <div className="atelier-storyboard-timeline-strip-head"><span>时间线轨道</span><span>{clips.length} 个视频片段 · {tracks.length} 条轨道</span></div>
          <div className="atelier-storyboard-timeline-ruler"><span>0s</span><span>{formatSeconds(timelineSeconds * .25)}</span><span>{formatSeconds(timelineSeconds * .5)}</span><span>{formatSeconds(timelineSeconds * .75)}</span><span>{formatSeconds(timelineSeconds)}</span></div>
          <div className="atelier-storyboard-timeline-tracks">
            {tracks.map((track) => <div key={asText(track.id)} className="atelier-storyboard-timeline-track" data-kind={asText(track.kind)}>
              <span className="atelier-storyboard-timeline-track-name">{asText(track.name) || `${asText(track.kind) === 'video' ? '视频' : asText(track.kind) === 'audio' ? '音频' : '字幕'} ${track.index || ''}`}</span>
              <div className="atelier-storyboard-timeline-track-lane">
                {asArray(track.clips).map((clip, clipIndex) => {
                  const start = Math.max(0, Number(clip.start_frame) || 0);
                  const duration = Math.max(1, Number(clip.duration_frames) || 1);
                  const left = visibleTimeline?.duration_frames ? Math.min(100, start / Number(visibleTimeline.duration_frames) * 100) : 0;
                  const width = visibleTimeline?.duration_frames ? Math.min(100 - left, Math.max(.6, duration / Number(visibleTimeline.duration_frames) * 100)) : 100;
                  const shot = shotForClip(clip, shots);
                  const shotIndex = shot ? shots.indexOf(shot) : -1;
                  const label = shot ? shotLabel(shot, shotIndex) : asText(clip.text || clip.media_id || clip.id) || '片段';
                  const content = <><span>{shotIndex >= 0 ? String(shotIndex + 1).padStart(2, '0') : '•'}</span><strong>{label}</strong></>;
                  return shot && onOpenShot
                    ? <button key={asText(clip.id) || clipIndex} type="button" className="atelier-storyboard-timeline-clip" style={{left: `${left}%`, width: `${width}%`}} onClick={() => openShot(shot)} title={`打开 ${label}`}>{content}</button>
                    : <div key={asText(clip.id) || clipIndex} className="atelier-storyboard-timeline-clip" style={{left: `${left}%`, width: `${width}%`}} title={label}>{content}</div>;
                })}
              </div>
            </div>)}
            {!tracks.length ? <div className="atelier-storyboard-timeline-no-shots">时间轴没有轨道片段。</div> : null}
          </div>
        </div>

        {stale ? <div className="atelier-storyboard-timeline-stale"><AlertCircle size={13} /><span>镜头选用的素材已变化，当前剪辑时间轴需要更新。</span><button type="button" className="btn" disabled={assembling || busy || !onAssembleTimeline || !selectedMediaShotCount} onClick={() => void assemble()} title={!selectedMediaShotCount ? '先采用生成版本或选用来源素材' : '按镜头当前选用的素材更新时间轴'}>{assembling ? <RefreshCw size={11} className="animate-spin" /> : <RefreshCw size={11} />}更新时间轴</button></div> : null}

      </> : null}

      <section className="atelier-review-matrix" aria-label="审片矩阵">
        <header className="atelier-review-matrix-header">
          <div><span className="atelier-review-matrix-kicker"><Clapperboard size={12} />审片矩阵</span><strong>先看故事，再看画面</strong><p>按分镜顺序核对场次、节拍、采用版本与画面风险；这里只记录查看状态，不批准、不重拍。</p></div>
          <div className="atelier-review-matrix-count"><b>{reviewRows.length}</b><span>镜头待看</span></div>
        </header>
        <div className="atelier-review-matrix-legend"><span><i data-kind="ok" />技术检查</span><span><i data-kind="watch" />需人工判断</span><span><i data-kind="missing" />记录待补</span></div>
        <div className="atelier-review-matrix-list">
          {reviewRows.length ? reviewRows.map(({shot, index, scene, beat, take, continuity, anchor}) => {
            const imagePath = framePathFor(shot);
            const videoPath = reviewVideoPath(shot);
            const mediaPath = imagePath || videoPath;
            const qa = asRecord(take?.qa);
            const findings = [...asArray(qa.findings), ...asArray(asRecord(qa.visual).findings)].map((item) => asText(item?.message || item?.detail || item)).filter(Boolean);
            const warnings = [...asArray(qa.warnings), ...asArray(asRecord(qa.visual).warnings)].map(asText).filter(Boolean);
            const reviewFlags = reviewRiskSummary(take || {}, continuity, anchor);
            const takeShort = asText(take?.id).slice(-12) || '未采用';
            return <article className="atelier-review-card" data-shot-id={asText(shot.id)} data-state={reviewFlags.length ? 'watch' : 'ready'}>
              <button type="button" className="atelier-review-card-main" onClick={() => openShot(shot)} title={`打开第 ${index + 1} 个镜头`}>
                <span className="atelier-review-card-index">{String(index + 1).padStart(2, '0')}</span>
                <ReviewFrame workspaceRoot={workspaceRoot || ''} shot={shot} index={index} />
                <span className="atelier-review-card-copy">
                  <strong>{reviewShotCopy(shot, index)}</strong><span className="atelier-review-card-prompt">{reviewPrompt(shot) || "画面描述待补"}</span>
                  <small>{sceneNames[scene] || scene || '未关联场景'} · {beatNames[beat] || beat || '未关联段落'}</small>
                  <span className="atelier-review-card-meta"><span>{asText(shot.shot) || '构图待定'}</span><span>{seconds(shot.duration_seconds).toFixed(1)}s</span><span title={asText(take?.id)}>采用 {takeShort}</span></span>
                  <span className="atelier-review-card-flags">{reviewFlags.length ? reviewFlags.slice(0, 3).map((flag) => <em key={flag}>{flag}</em>) : <em data-ok="true">技术检查已记录 · 待人工看片</em>}</span>
                  <span className="atelier-review-card-evidence">{warnings[0] || findings[0] || (mediaPath ? (imagePath ? '已有镜头画面，可逐镜核对构图与连续性' : '已载入采用视频，可播放核对构图与连续性') : '尚未登记可读的镜头画面')}</span>
                </span>
              </button>
            </article>;
          }) : <div className="atelier-review-matrix-empty"><Film size={16} /><div><strong>还没有可审的镜头</strong><span>先补充分镜和采用版本，再按顺序审片。</span></div></div>}
        </div>
        <footer className="atelier-review-matrix-footer"><span>技术检查与人工判断分开记录。未点击采用、重拍或批准。</span><span>{reviewRows.filter((row) => selectedTake(row.shot)).length}/{reviewRows.length} 个镜头已有采用版本</span></footer>
      </section>

      <div className="atelier-storyboard-timeline-list">
        <div className="atelier-storyboard-timeline-list-head"><span>分镜顺序</span><span>采用版本 · 剪辑状态</span></div>
        {shots.length ? shots.map((shot, index) => {
          const clip = visibleLoadState === 'ready' ? clipForShot(clips, shot) : null;
          const isCurrentBeat = Boolean(selectedBeatId) && asText(shot.beat_id) === selectedBeatId;
          const isSelectedObject = sameCreativeObject(selectedObject, {type: 'shot', id: asText(shot.id)})
            || sameCreativeObject(selectedObject, {type: 'scene', id: asText(shot.scene_id)});
          const continuity = continuityLabel(shot, index);
          const anchor = anchorLabel(shot);
          const clipSeconds = clip ? Number(clip.duration_frames || 0) / fps : 0;
          const timelineStatus = visibleLoadState === 'ready'
            ? clip ? `${stale ? '已过期' : '已加入剪辑'} · ${formatSeconds(clipSeconds)}` : '未加入剪辑'
            : visibleLoadState === 'loading' ? '读取中'
              : visibleLoadState === 'error' ? '状态未知'
                : projectID ? '未上时间线' : '待关联项目';
          return <button key={asText(shot.id) || index} type="button" className="atelier-storyboard-timeline-row" data-shot-id={asText(shot.id)} data-beat-id={asText(shot.beat_id)} data-active={isSelectedObject} data-current-beat={isCurrentBeat} aria-current={isSelectedObject ? 'true' : undefined} onClick={() => openShot(shot)}>
            <span className="atelier-storyboard-timeline-row-index">{String(index + 1).padStart(2, '0')}</span>
            <span className="atelier-storyboard-timeline-row-copy"><strong>{shotLabel(shot, index)}</strong><span className="atelier-storyboard-timeline-row-meta"><small>{asText(shot.scene_id) || '未关联场景'} · {asText(shot.beat_id) || '未关联段落'}</small>{isCurrentBeat ? <span className="atelier-storyboard-timeline-row-tag is-current">当前段落</span> : null}<span className="atelier-storyboard-timeline-row-tag" data-state={continuity.state} title="稿件中保存的相邻镜头复核记录；镜头版本变化后仍需确认记录是否有效">{continuity.label}</span>{anchor ? <span className="atelier-storyboard-timeline-row-tag" data-state={`anchor-${anchor.state}`} title="来自当前创作稿的身份锚点记录">{anchor.label}</span> : null}</span></span>
            <span className="atelier-storyboard-timeline-row-take"><Film size={11} />{takeLabel(shot)}</span>
            <span className="atelier-storyboard-timeline-row-duration">{seconds(shot?.duration_seconds).toFixed(1)}s</span>
            <span className="atelier-storyboard-timeline-row-state" data-ready={Boolean(clip)}>{timelineStatus}</span>
            <ArrowRight size={12} className="atelier-storyboard-timeline-row-arrow" />
          </button>;
        }) : <div className="atelier-storyboard-timeline-list-empty">还没有分镜，先在分镜视图补充镜头。</div>}
      </div>

      {visibleLoadState === 'ready' && visibleTimeline?.markers?.length ? <div className="atelier-storyboard-timeline-footnote">已读取 {visibleTimeline.markers.length} 个时间标记；镜头编辑仍在分镜和剪辑工作台完成。</div> : null}
    </section>
  );
}


















