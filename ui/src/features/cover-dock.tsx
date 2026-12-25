import {useEffect, useLayoutEffect, useMemo, useRef, useState} from 'react';
import {RotateCcw, ScanLine, TextAlignCenter, TextAlignEnd, TextAlignStart} from 'lucide-react';
import {callCapability, readArtifactBytes, readPreviewFile} from '../api/capability';
import type {Artifact, CoverMetadata, CoverOutput} from './timeline/types';
import {parseConfirmedCoverCopy} from './cover-copy';
import {retryCapacity, isCapacityError} from '../utils/capability-retry';
import {videoArtifacts} from '../utils/project-status';
import {candidateLabel} from '../utils/delivery-candidate';
import {coverPreviewKey, currentCoverPreview, type CoverAdjustments, type CoverBox, type CoverCanvasLayer, type CoverLayer, type CoverStyleOverrides, type CoverTitleAlignment, type CoverTitleLayout, type CoverTitleLine, type CoverTypography} from '../utils/cover-preview';
import {coverSourceFrame, type CoverSourceFrame, type CoverTimelineContext} from '../utils/cover-source-frame';
import {CoverFramePicker} from './cover-frame-picker';
import {CoverTypographyFields} from './cover-typography';
import {CoverDecorationFields} from './cover-decoration';
import {CoverCanvas} from './cover-canvas';
import {coverTemplateKey, coverTemplateLabel, coverTemplateReference, matchesCoverTemplatePin, resolveDefaultCoverTemplate, resolveSavedCoverTemplate, selectableCoverTemplates, type CoverTemplate, type CoverTemplatePin} from '../utils/cover-template';

type CoverContext = CoverTimelineContext & {
  local_files?: string[];
  timeline_revision?: number;
  timeline_sha256?: string;
  videos?: Artifact[];
  latest_video?: Artifact | null;
  latest_cover?: Artifact | null;
  default_cover_template?: CoverTemplatePin & {template_id: string; pack_version?: string; style_id?: string};
  cover_draft?: {
    title?: string;
    detail?: string;
    video_artifact_id?: string;
    source_time_ms?: number;
    notes?: string;
    typography?: CoverTypography;
    title_layout?: CoverTitleLayout;
    adjustments?: CoverAdjustments;
    style_overrides?: CoverStyleOverrides;
    cover_ratio?: string;
    cover_focus_x?: number;
    cover_focus_y?: number;
    cover_template?: CoverTemplatePin & {template_id: string; pack_version?: string; style_id?: string};
    source_frame?: CoverSourceFrame;
    image_path?: string;
    image_sha256?: string;
  } | null;
  delivery_bundle?: {state?: string; cover_state?: string};
};

type CoverRenderResult = {
  template_id: string;
  pack_id?: string;
  pack_version?: string; pack_content_sha256?: string;
  style_id?: string;
  brand_id?: string;
  template_sha256?: string;
  engine_version?: string;
  files?: Array<{path: string; width: number; height: number; format: string; sha256?: string; size_bytes?: number}>;
  preview_data_url?: string;
  canvas?: {width: number; height: number};
  preview_layers?: {role: CoverLayer; line?: number; data_url: string}[];
  quality?: {title_safe_score?: number; text_boxes?: CoverBox[]; title_font_size?: number};
  warnings?: string[];
};

const titleAlignments = [
  {value: 'left', label: '左对齐', Icon: TextAlignStart},
  {value: 'center', label: '居中', Icon: TextAlignCenter},
  {value: 'right', label: '右对齐', Icon: TextAlignEnd},
] satisfies {value: CoverTitleAlignment; label: string; Icon: typeof TextAlignCenter}[];

function stamp() {
  return new Date().toISOString().replace(/[-:TZ.]/g, '').slice(0, 14);
}

function coverPreviewError(error: string) {
  const payload = error.indexOf('{"code"');
  if (payload >= 0) {
    try { return String(JSON.parse(error.slice(payload)).message || error); } catch {}
  }
  return error;
}

function coverStateLabel(state?: string) {
  if (state === 'approved') return '已确认';
  if (state === 'stale') return '已过期';
  if (state === 'draft') return '草案';
  if (state === 'editing') return '预览更新中';
  if (state === 'preview') return '预览待确认';
  if (state === 'missing') return '未生成';
  return state || '未生成';
}

export function CoverDock({workspace, projectId, artifacts = [], active = true, videoId, onVideoChange, onRegistered, onDraftChange, onBackToVideo, finishDelivery = false, deliveryBusy = false, sourceFrame, onSourceFrameChange, onCaptureTimelineFrame, timelineDirty = false, timelinePlayhead = 0}: {
  workspace: string;
  projectId: string;
  artifacts?: Artifact[];
  active?: boolean;
  videoId?: string;
  onVideoChange?: (videoId: string) => void;
  onRegistered?: (cover: Artifact, video: Artifact) => void | Promise<void>;
  onDraftChange?: (changed: boolean) => void;
  onBackToVideo: () => void;
  finishDelivery?: boolean;
  deliveryBusy?: boolean;
  sourceFrame?: CoverSourceFrame | null;
  onSourceFrameChange?: (frame: CoverSourceFrame | null) => void;
  onCaptureTimelineFrame?: (frame: number) => Promise<CoverSourceFrame>;
  timelineDirty?: boolean;
  timelinePlayhead?: number;
}) {
  const videos = useMemo(() => videoArtifacts(artifacts).filter((item) => item.ready !== false), [artifacts]);
  const [localVideoId, setLocalVideoId] = useState('');
  const selectedVideoId = videoId ?? localVideoId;
  const [context, setContext] = useState<CoverContext | null>(null);
  const [chosenFrame, setChosenFrame] = useState<{videoId: string; timeMs: number; still?: string; image?: string; digest?: string} | null>(null);
  const [savedSourceFrame, setSavedSourceFrame] = useState<CoverSourceFrame | null>(null);
  const activeSourceFrame = sourceFrame === undefined ? savedSourceFrame : sourceFrame;
  const [title, setTitle] = useState('');
  const [titleLayout, setTitleLayout] = useState<CoverTitleLayout>();
  const [selectedTitleLine, setSelectedTitleLine] = useState(0);
  const [detail, setDetail] = useState<string>();
  const [typography, setTypography] = useState<CoverTypography>({});
  const [adjustments, setAdjustments] = useState<CoverAdjustments>({});
  const [styleOverrides, setStyleOverrides] = useState<CoverStyleOverrides>({});
  const [selectedLayer, setSelectedLayer] = useState<CoverLayer>('title');
  const [focusY, setFocusY] = useState(42);
  const [focusX, setFocusX] = useState(50);
  const [rendered, setRendered] = useState<{key: string; frameKey: string; result: CoverRenderResult} | null>(null);
  const [previewError, setPreviewError] = useState('');
  const [previewAttempt, setPreviewAttempt] = useState(0);
  const previewRegion = useRef<HTMLDivElement>(null);
  const sourceRegion = useRef<HTMLDivElement>(null);
  const focusWorkArea = useRef(false);
  const [reselectingFrame, setReselectingFrame] = useState(false);
  const [inspector, setInspector] = useState<'text' | 'picture'>('text');
  const sourceCache = useRef<{key: string; path: Promise<string>} | null>(null);
  const [previewSession] = useState(() => crypto.randomUUID());
  const [confirmedCover, setConfirmedCover] = useState<Artifact | null>(null);
  const [existingCoverUrl, setExistingCoverUrl] = useState('');
  const [imagePath, setImagePath] = useState('');
  const [sourceFrameUrl, setSourceFrameUrl] = useState('');
  const [timelineFrameInput, setTimelineFrameInput] = useState(timelinePlayhead);
  const [busy, setBusy] = useState('');
  const [status, setStatus] = useState('在成片中选择封面画面。');
  const [error, setError] = useState('');
  const [contextAttempt, setContextAttempt] = useState(0);
  const [templateKey, setTemplateKey] = useState('neutral-title-v1|||');
  const [templatePin, setTemplatePin] = useState<CoverTemplatePin>({});
  const [templates, setTemplates] = useState<CoverTemplate[]>([]);
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [catalogError, setCatalogError] = useState('');
  const [catalogWarnings, setCatalogWarnings] = useState<string[]>([]);
  const [catalogAttempt, setCatalogAttempt] = useState(0);
  const [ratio, setRatio] = useState('3:4');
  const templateChosenByUser = useRef(false);

  const selectedTemplate = templates.find((item) => coverTemplateKey(item) === templateKey && matchesCoverTemplatePin(item, templatePin));
  const templateOptions = selectableCoverTemplates(templates);
  const historicalTemplate = selectedTemplate && !templateOptions.includes(selectedTemplate) ? selectedTemplate : undefined;
  const editor = selectedTemplate?.editor;
  const brandAvailable = Boolean(selectedTemplate?.signature_cn || selectedTemplate?.signature_en);
  const activeTypography: CoverTypography = {...typography, brand: brandAvailable ? typography.brand : undefined};
  const plainBackground = activeTypography.plain_background ?? editor?.typography.plain_background ?? false;
  const coverDetail = detail ?? editor?.detail ?? '';
  const activeTitleLayout = titleLayout;
  const titleParts = title.trim().split('\n');
  const titleError = titleParts.length > 2 ? '主标题最多两行，请合并多余的行。'
    : titleParts.length === 2 && titleParts.some(part => !part.trim()) ? '请填写两行标题。'
    : Array.from(titleParts.join('')).length > 30 ? '主标题最多 30 字，换行符不计入。' : '';
  const templateId = selectedTemplate?.id || '';
  const templateReference = coverTemplateReference(selectedTemplate);

  useEffect(() => {
    if (templatePin.pack_id || templatePin.pack_content_sha256 || templatePin.template_sha256 || selectedTemplate) return;
    const legacyId = templateKey.split('|')[0];
    const migrated = templates.find((item) => item.aliases?.includes(legacyId));
    if (migrated) setTemplateKey(coverTemplateKey(migrated));
  }, [templates, templateKey, templatePin, selectedTemplate]);

  useEffect(() => {
    let active = true;
    const cacheKey='workbench.cover.catalog.v1:'+workspace;
    setCatalogLoading(true); setCatalogError('');setCatalogWarnings([]);
    void retryCapacity(() => callCapability<{templates: CoverTemplate[]; warnings?: string[]}>('media.cover.template.list', {workspace_root: workspace}), () => active)
      .then((result) => {
        if (!active) return;
        setTemplates(result.templates || []);
        try {sessionStorage.setItem(cacheKey,JSON.stringify(result.templates || []))} catch {/* optional cache */}
        setCatalogWarnings(result.warnings || []);
      }).catch((reason) => {
        if (!active) return;
        if(/transport closed|channel closed|broken pipe|connection reset|暂时不可用/i.test(String(reason))){
          try {
            const cached=JSON.parse(sessionStorage.getItem(cacheKey)||'[]') as CoverTemplate[];
            if(Array.isArray(cached)&&cached.length&&cached.every(t=>t?.id&&t?.name)){
              setTemplates(cached);
              setCatalogWarnings(['连接暂时中断，正在使用本次会话的本地模板目录。生成时仍将核验模板版本。']);
              return;
            }
          } catch {/* ignore an unreadable cache */}
        }
        setTemplates([]); setCatalogError(reason instanceof Error ? reason.message : String(reason));
      }).finally(() => {if (active) setCatalogLoading(false);});
    return () => {active = false;};
  }, [workspace, catalogAttempt]);

  const selectedVideo = videos.find((item) => item.artifact_id === selectedVideoId) || null;
  const canOpenEditor = videos.length > 0 || Boolean(context?.timeline?.tracks.some(track => track.kind === 'video' && !track.muted && track.clips.length > 0));
  const effectiveRatio = ratio;
  const width = effectiveRatio === '16:9' ? 1920 : 1080;
  const height = effectiveRatio === '16:9' ? 1080 : effectiveRatio === '9:16' ? 1920 : effectiveRatio === '1:1' ? 1080 : 1440;
  const matchingCover = confirmedCover?.cover?.video_artifact_id === selectedVideoId ? confirmedCover :
    artifacts.find(item => item.cover?.video_artifact_id === selectedVideoId && item.cover.state === 'approved');
  const approved = matchingCover?.cover;
  const hasCurrentVideo = Boolean(selectedVideo?.lineage?.timeline_sha256 &&
    selectedVideo.lineage.timeline_sha256 === context?.timeline_sha256 &&
    selectedVideo.lineage.timeline_revision === context?.timeline_revision);
  const background = chosenFrame?.videoId === selectedVideoId && chosenFrame?.image ? chosenFrame : undefined;
  const sourceDigest = background?.digest || activeSourceFrame?.sha256;
  const chosenTimeMs = chosenFrame?.videoId === selectedVideoId ? chosenFrame.timeMs : activeSourceFrame?.time_ms ?? (approved?.template_id === 'external-finish' ? null : approved?.source_time_ms ?? null);
  const pickingFrame = reselectingFrame || chosenTimeMs === null;
  useLayoutEffect(() => {
    if (!active || !focusWorkArea.current) return;
    focusWorkArea.current = false;
    (pickingFrame ? sourceRegion : previewRegion).current?.focus({preventScroll: true});
  }, [active, pickingFrame]);
  const inputKey = coverPreviewKey({...templateReference, video: selectedVideoId, source: sourceDigest, time: chosenTimeMs,
    template: templateId, width, height, title, detail: coverDetail, focus: focusY, focus_x: focusX,
    typography: activeTypography, adjustments, title_layout: activeTitleLayout, style_overrides: styleOverrides});
  const useTimelinePicture = !background && !activeSourceFrame && hasCurrentVideo &&
    selectedVideo?.renderer !== 'external-finish' && !selectedVideo?.renderer?.startsWith('account-grade/');
  const frameKey = JSON.stringify([workspace, projectId, selectedVideoId, chosenTimeMs, sourceDigest || '', useTimelinePicture]);
  const approvedOutput = approved?.outputs?.[0];
  const approvedKey = approved ? coverPreviewKey({...approved, video: approved.video_artifact_id, source: approved.source_frame_sha256,
    time: approved.source_time_ms, template: approved.template_id, width: approvedOutput?.width || 0, height: approvedOutput?.height || 0,
    title: approved.title || '', detail: approved.detail || '', focus_x: Math.round((approved.focus_x ?? .5) * 100),
    focus: Math.round((approved.focus_y ?? .42) * 100)}) : '';
  const draftChanged = Boolean(context && (title.trim() || approved) && chosenTimeMs !== null && inputKey !== approvedKey);
  useEffect(() => {onDraftChange?.(draftChanged);}, [draftChanged, onDraftChange]);
  const renderResult = currentCoverPreview(inputKey, rendered);
  const displayResult = rendered?.frameKey === frameKey && rendered.result.canvas?.width === width && rendered.result.canvas?.height === height
    ? rendered.result : null;
  const selectedStill = activeSourceFrame ? sourceFrameUrl : chosenFrame?.videoId === selectedVideoId ? chosenFrame.still : undefined;
  const previewImage = displayResult?.preview_data_url || selectedStill || (chosenTimeMs === null || approved?.source_time_ms === chosenTimeMs ? existingCoverUrl : '');
  const coverState = approvedKey === inputKey ? approved?.state : renderResult ? 'preview' : previewError ? 'missing' : chosenTimeMs !== null ? 'editing' : 'missing';
  const renderedTitleLines = renderResult?.quality?.text_boxes?.filter(box => box.role === 'title' && box.line) ?? [];
  const visibleTitleLines = displayResult?.quality?.text_boxes?.filter(box => box.role === 'title' && box.line) ?? [];
  const lineCount = titleParts.length === 2 ? 2 : renderedTitleLines.length || (title.trim() ? 1 : 0);
  const lineIndex = Math.min(selectedTitleLine, Math.max(0, lineCount - 1));
  const linePlacement = activeTitleLayout?.lines[lineIndex];
  const lineBox = visibleTitleLines.find(box => box.line === lineIndex + 1);
  const lineAlign = linePlacement?.align ?? lineBox?.align ?? typography.title?.align ?? editor?.typography.title?.align ?? 'center';

  function selectTemplate(key: string) {
    templateChosenByUser.current = true;
    setTemplateKey(key);
    setTemplatePin({});
    setTypography({});
    setStyleOverrides({});
    setTitleLayout(undefined);
    setSelectedTitleLine(0);
  }

  function changeTitle(value: string) {
    setTitle(value);
    if (!titleLayout) return;
    const parts = value.trim().split('\n');
    if (parts.length > 2 || parts.some(part => !part.trim())) return;
    setTitleLayout({lines: parts.map((_, index) => titleLayout.lines[index] ?? {})});
  }

  function editTitleLine(index: number, update: (line: CoverTitleLine) => CoverTitleLine) {
    if (titleError || !title.trim()) return;
    const parts = !activeTitleLayout && titleParts.length === 1 && renderedTitleLines.length > 1
      ? renderedTitleLines.map(box => box.text ?? '') : titleParts;
    if (index >= parts.length || parts.some(part => !part.trim())) return;
    setTitle(parts.join('\n'));
    setTitleLayout({lines: parts.map((_, i) => {
      const line = activeTitleLayout?.lines[i] ?? {};
      return i === index ? update(line) : line;
    })});
  }

  function selectCanvasLayer(layer: CoverCanvasLayer) {
    setInspector('text');
    if (layer === 'title-1' || layer === 'title-2') {
      setSelectedTitleLine(layer === 'title-1' ? 0 : 1);
      setSelectedLayer('title');
    } else {
      setSelectedLayer(layer);
    }
  }

  function moveCanvasLayer(layer: CoverCanvasLayer, position: {x: number; y: number}) {
    if (layer === 'title-1' || layer === 'title-2') {
      editTitleLine(layer === 'title-1' ? 0 : 1, line => ({...line, ...position}));
    } else {
      const align = renderResult?.quality?.text_boxes?.find(box => box.role === layer)?.align;
      setTypography(previous => ({...previous, [layer]: {...previous[layer], align, ...position}}));
    }
  }

  async function refreshContext(isActive = () => true) {
    const result = await retryCapacity(() => callCapability<CoverContext>('media.workbench.cover.context', {
      workspace_root: workspace,
      project_id: projectId,
    }), isActive);
    if (!isActive()) return result;
    setContext(result);
    const latestCover = result?.latest_cover?.cover?.template_id === 'external-finish' ? undefined : result?.latest_cover?.cover;
    const draft = result?.cover_draft;
    if (latestCover) {
      setConfirmedCover(result.latest_cover || null);
      setStatus(`已有封面：${coverStateLabel(latestCover.state)}`);
    } else {
      setConfirmedCover(null);
    }
    if (!context) {
      const savedTemplate = draft?.cover_template || latestCover;
      const resolvedDefault = !savedTemplate && result.default_cover_template
        ? resolveDefaultCoverTemplate(templates, result.default_cover_template)
        : undefined;
      const exactSaved = savedTemplate ? resolveSavedCoverTemplate(templates, savedTemplate) : undefined;
      const template = exactSaved || savedTemplate || resolvedDefault || result.default_cover_template;
      if (template) {
        const templateItem = 'id' in template ? template : {id: template.template_id || 'neutral-title-v1', ...template};
        setTemplateKey(coverTemplateKey(templateItem));
        setTemplatePin('id' in template ? coverTemplateReference(template) : template);
      }
      setTitle(draft?.title || latestCover?.title || '');
      setDetail(draft ? draft.detail ?? (draft.style_overrides ? '' : undefined) : latestCover?.detail ?? (latestCover?.style_overrides ? '' : undefined));
      setTypography(draft?.typography ?? latestCover?.typography ?? {});
      setTitleLayout(draft ? draft.title_layout : latestCover?.title_layout);
      setSelectedTitleLine(0);
      setAdjustments(draft?.adjustments ?? latestCover?.adjustments ?? {});
      setStyleOverrides(draft?.style_overrides ?? latestCover?.style_overrides ?? {});
      if (!latestCover && draft?.title) setStatus('已载入封面草稿。');
      const output = latestCover?.outputs?.[0];
      const approvedRatio = output ? ({'0.75': '3:4', '0.5625': '9:16', '1': '1:1', [String(16 / 9)]: '16:9'})[String(output.width / output.height)] : undefined;
      setRatio(draft?.cover_ratio || approvedRatio || '3:4');
      setFocusY(draft?.cover_focus_y ?? Math.round((latestCover?.focus_y ?? .42) * 100));
      setFocusX(draft?.cover_focus_x ?? Math.round((latestCover?.focus_x ?? .5) * 100));
      setSavedSourceFrame(draft?.source_frame || null);
      setTimelineFrameInput(draft?.source_frame?.frame ?? timelinePlayhead);
      const nextVideo = [draft?.video_artifact_id, latestCover?.video_artifact_id, result.latest_video?.artifact_id]
        .map(id => videos.find(video => video.artifact_id === id)).find(Boolean) || videos[0];
      if (nextVideo) {
        const nextId = nextVideo.artifact_id;
        const timeMs = draft?.video_artifact_id === nextId ? draft.source_time_ms
          : latestCover?.video_artifact_id === nextId ? latestCover.source_time_ms : undefined;
        if (videoId === undefined) setLocalVideoId(nextId);
        else if (!videoId && draft?.video_artifact_id === nextId && draft.typography) onVideoChange?.(nextId);
        if (typeof timeMs === 'number') setChosenFrame({videoId: nextId, timeMs,
          image: draft?.video_artifact_id === nextId ? draft.image_path : undefined,
          digest: draft?.video_artifact_id === nextId ? draft.image_sha256 : undefined});
      }
    }
    return result;
  }

  useEffect(() => {
    let cancelled = false;
    setError('');
    void refreshContext(() => !cancelled).catch((reason) => {
      if (!cancelled) setError(isCapacityError(reason) ? '封面信息暂时未能读取，请重试。视频导出仍可继续。' : reason instanceof Error ? reason.message : String(reason));
    });
    return () => { cancelled = true; };
  }, [workspace, projectId, contextAttempt]);

  useEffect(() => {
    if (!context || catalogLoading || templateChosenByUser.current || context.cover_draft?.cover_template || context.latest_cover?.cover || !context.default_cover_template) return;
    const current = resolveDefaultCoverTemplate(templates, context.default_cover_template);
    if (!current) return;
    setTemplateKey(coverTemplateKey(current));
    setTemplatePin(coverTemplateReference(current));
  }, [context, templates, catalogLoading]);

  useEffect(() => {
    setExistingCoverUrl('');
    if (!matchingCover?.artifact_id) return;
    let cancelled = false;
    let objectUrl = '';
    void readArtifactBytes(workspace, matchingCover.artifact_id).then((bytes) => {
      if (cancelled) return;
      const copy = new Uint8Array(bytes.byteLength);
      copy.set(bytes);
      objectUrl = URL.createObjectURL(new Blob([copy.buffer], {type: matchingCover.kind || 'image/png'}));
      setExistingCoverUrl(objectUrl);
    }).catch(() => undefined);
    return () => {
      cancelled = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [matchingCover?.artifact_id, matchingCover?.kind, workspace]);

  useEffect(() => {
    setSourceFrameUrl('');
    if (!activeSourceFrame?.path) return;
    let cancelled = false;
    let objectUrl = '';
    void readPreviewFile(workspace, activeSourceFrame.path).then(({bytes}) => {
      if (cancelled) return;
      const copy = new Uint8Array(bytes.byteLength);
      copy.set(bytes);
      objectUrl = URL.createObjectURL(new Blob([copy.buffer], {type: 'image/png'}));
      setSourceFrameUrl(objectUrl);
    }).catch(reason => {
      if (!cancelled) setError(reason instanceof Error ? reason.message : '无法读取已保存的封面画面，请重新选帧。');
    });
    return () => {
      cancelled = true;
      if (objectUrl) URL.revokeObjectURL(objectUrl);
    };
  }, [workspace, activeSourceFrame?.path, activeSourceFrame?.sha256]);

  useEffect(() => {
    if (activeSourceFrame) {
      setTimelineFrameInput(activeSourceFrame.frame);
      if (!context?.cover_draft?.title) setStatus('已选取当前时间线画面。');
    } else {
      setTimelineFrameInput(timelinePlayhead);
    }
  }, [timelinePlayhead, activeSourceFrame?.sha256, activeSourceFrame?.frame, context?.cover_draft?.title]);

  async function saveCoverDraft() {
    return callCapability('media.workbench.cover.draft.save', {
      workspace_root: workspace, project_id: projectId, title: title.trim(), detail: coverDetail.trim(),
      artifact_id: activeSourceFrame ? undefined : selectedVideo?.artifact_id, source_time_ms: chosenTimeMs ?? undefined,
      image_path: background?.image, sha256: background?.digest,
      source_frame: activeSourceFrame || undefined,
      cover_template: templateReference, typography: activeTypography, title_layout: activeTitleLayout, cover_ratio: effectiveRatio,
      cover_focus_x: focusX, cover_focus_y: focusY, adjustments, style_overrides: styleOverrides, note: context?.cover_draft?.notes,
    });
  }

  async function saveDraftOnly() {
    setBusy('draft'); setError('');
    try {
      await saveCoverDraft();
      setStatus('封面草稿已保存。');
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally { setBusy(''); }
  }

  async function imageDigest(bytes: Uint8Array) {
    return Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256', new Uint8Array(bytes))), b => b.toString(16).padStart(2, '0')).join('');
  }
  async function useImage() {
    if (!selectedVideo || !imagePath.trim()) return;
    setBusy('image'); setError('');
    try {
      const path = imagePath.trim();
      if (!/\.(png|jpe?g)$/i.test(path)) throw new Error('请选择项目内的 PNG 或 JPEG 图片。');
      const {bytes} = await readPreviewFile(workspace, path);
      const digest = await imageDigest(bytes);
      const bitmap = await createImageBitmap(new Blob([new Uint8Array(bytes)]));
      bitmap.close();
      setSavedSourceFrame(null); onSourceFrameChange?.(null);
      setChosenFrame({videoId: selectedVideo.artifact_id, timeMs: 0, image: path, digest});
      setReselectingFrame(false); setPreviewError(''); setPreviewAttempt(v => v + 1);
      setStatus('已使用项目图片作为底图。');
    } catch (e) {setError(e instanceof Error ? e.message : '底图读取失败。');}
    finally {setBusy('');}
  }
  function sourceForFrame() {
    if (sourceCache.current?.key === frameKey) return sourceCache.current.path;
    const video = selectedVideo;
    const timeMs = chosenTimeMs;
    const path = (async () => {
      if (background?.image) {
        const {bytes} = await readPreviewFile(workspace, background.image);
        if (await imageDigest(bytes) !== background.digest) throw new Error('底图已变化，请重新选择图片。');
        return background.image;
      }
      if (activeSourceFrame) return activeSourceFrame.path;
      if (!video || timeMs === null) throw new Error('请从成片选取一帧。');
      if (useTimelinePicture && context) {
        const request = coverSourceFrame(context, video, timeMs);
        const frame = await callCapability<{state: string; path?: string; blockers?: string[]}>('media.workbench.timeline.frame', {workspace_root: workspace, ...request});
        if (frame.state === 'ready' && frame.path) return frame.path;
        throw new Error(frame.blockers?.join('；') || '封面底图尚未生成，请重试。');
      }
      const extracted = await callCapability<{files?: string[]}>('media.toolkit.frames.extract', {
        workspace_root: workspace, path: video.path,
        output_dir: `.himind-media/workbench-covers/${projectId}/preview/${previewSession}/${video.artifact_id}`,
        // The player rounds presentation timestamps to milliseconds. Seek
        // just before that value so a frame rounded up is not skipped.
        times_ms: [Math.max(0, timeMs - 1)], format: 'png',
      });
      if (!extracted.files?.[0]) throw new Error('未能从成片抽取封面底图。');
      return extracted.files[0];
    })();
    sourceCache.current = {key: frameKey, path};
    void path.catch(() => {if (sourceCache.current?.path === path) sourceCache.current = null;});
    return path;
  }

  function coverRenderRequest(source: string) {
    return {
      workspace_root: workspace, source_image: source, ...templateReference,
      title: title.trim(), detail: coverDetail.trim(), typography: activeTypography, title_layout: activeTitleLayout, adjustments,
      style_overrides: styleOverrides, focus_x: focusX / 100, focus_y: focusY / 100, outputs: [{width, height, format: 'png'}],
    };
  }

  useEffect(() => {
    if (!active || !context || (!selectedVideo && !activeSourceFrame) || chosenTimeMs === null || !selectedTemplate || catalogError || titleError) return;
    let current = true;
    setPreviewError('');
    const timer = window.setTimeout(() => {
      void sourceForFrame().then(source => {
        if (!current) return;
        return retryCapacity(() => callCapability<CoverRenderResult>('media.cover.layout.render', {
          ...coverRenderRequest(source), preview_only: true,
        }), () => current);
      }).then(result => {
        if (current && result) setRendered({key: inputKey, frameKey, result});
      }).catch((reason: unknown) => {
        if (current) setPreviewError(reason instanceof Error ? reason.message : String(reason));
      });
    }, selectedStill && !displayResult ? 0 : 180);
    return () => {current = false; window.clearTimeout(timer);};
  }, [active, inputKey, frameKey, previewAttempt, Boolean(context), catalogError, titleError, Boolean(selectedVideo), Boolean(activeSourceFrame)]);

  async function confirmCover() {
    if (!selectedVideo || chosenTimeMs === null || !renderResult || !title.trim()) return setError('请先生成视频，再确认配套封面。');
    setBusy('confirm'); setError('');
    try {
      const boundRevision = selectedVideo.lineage?.timeline_revision;
      const boundHash = selectedVideo.lineage?.timeline_sha256;
      if (!boundHash || !boundRevision) throw new Error('所选成片未记录时间线版本。请先从当前时间线导出成片，再生成封面。');
      const freshContext = await callCapability<CoverContext>('media.workbench.cover.context', {workspace_root: workspace, project_id: projectId});
      if (freshContext.timeline_sha256 !== boundHash || freshContext.timeline_revision !== boundRevision) {
        throw new Error('请选择当前时间线导出的成片，再确认配套封面。');
      }
      if (activeSourceFrame && (activeSourceFrame.timeline_sha256 !== boundHash || activeSourceFrame.timeline_revision !== boundRevision)) {
        throw new Error('封面选帧来自另一版时间线，请重新选取当前版本的画面。');
      }
      const source = await sourceForFrame();
      const output = await callCapability<CoverRenderResult>('media.cover.layout.render', {
        ...coverRenderRequest(source), output_dir: `.himind-media/workbench-covers/${projectId}/${stamp()}-${crypto.randomUUID()}`,
        filename: `${projectId}-cover`,
      });
      await saveCoverDraft();
      const files = output.files || [];
      if (!files.length) throw new Error('没有生成可交付的封面文件。');
      const outputs: CoverOutput[] = files.map((file) => ({width: file.width, height: file.height, path: file.path, sha256: file.sha256, size: file.size_bytes}));
      const metadata: CoverMetadata = {
        state: 'approved',
        video_artifact_id: selectedVideo.artifact_id,
        timeline_revision: boundRevision,
        timeline_sha256: boundHash,
        source_time_ms: chosenTimeMs,
        source_frame_sha256: sourceDigest,
        template_id: renderResult.template_id,
        pack_id: renderResult.pack_id,
        pack_version: renderResult.pack_version,
        pack_content_sha256: renderResult.pack_content_sha256,
        style_id: renderResult.style_id,
        brand_id: renderResult.brand_id,
        template_sha256: renderResult.template_sha256,
        engine_version: renderResult.engine_version,
        title: title.trim(),
        title_layout: activeTitleLayout,
        detail: coverDetail.trim(),
        typography: activeTypography,
        adjustments,
        style_overrides: styleOverrides,
        title_safe_score: Number(output.quality?.title_safe_score || 0),
        focus_x: focusX / 100,
        focus_y: focusY / 100,
        outputs,
      };
      const registered = await callCapability<any>('media.workbench.artifact.register', {
        workspace_root: workspace,
        project_id: projectId,
        path: files[0].path,
        artifact_id: `cover-${stamp()}-${crypto.randomUUID().slice(0, 8)}`,
        type: 'image/png',
        title: title.trim(),
        artifact_role: 'cover',
        renderer: `media-cover/${templateId}`,
        cover: metadata,
      });
      const registeredArtifact = registered?.artifact as Artifact | undefined;
      if (!registeredArtifact?.artifact_id) throw new Error('封面未登记到项目，请重试。');
      setConfirmedCover(registeredArtifact);
      setStatus('封面已确认。');
      await onRegistered?.(registeredArtifact, selectedVideo);
      await refreshContext().catch(() => setStatus('封面已确认，重新打开可刷新项目状态。'));
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
      setStatus('封面确认失败。');
    } finally { setBusy(''); }
  }

  return (
    <section className="cover-dock" aria-label="封面工作区">
      {error || catalogError ? <div className="cover-dock-messages">
        {error ? <div role="alert" className="cover-dock-error">{error} <button type="button" className="btn" disabled={Boolean(busy)} onClick={() => setContextAttempt((value) => value + 1)}>重试读取</button></div> : null}
        {catalogError ? <div role="alert" className="cover-dock-error">模板读取失败：{catalogError} <button type="button" className="btn" onClick={() => setCatalogAttempt(value => value + 1)}>重试模板</button></div> : null}
      </div> : null}
      {!canOpenEditor ? <div className="cover-dock-empty"><span>请先在剪辑时间线上添加画面，再从当前帧开始制作封面。</span><button type="button" className="btn" onClick={onBackToVideo}>返回剪辑</button></div> : (
        <fieldset className="cover-dock-grid m-0 min-w-0 border-0 p-0" disabled={Boolean(busy) || !context} aria-label="封面设置">
          <div className="cover-work-area">
            <header className="cover-work-toolbar">
              <h3>{pickingFrame ? '选择封面画面' : '封面预览'}</h3>
              {pickingFrame ? chosenTimeMs !== null && <button type="button" className="btn" onClick={() => {
                focusWorkArea.current = true;
                setReselectingFrame(false);
              }}>返回预览</button> : <button type="button" className="btn" onClick={() => {
                focusWorkArea.current = true;
                setReselectingFrame(true);
              }}><ScanLine size={14} />重新选帧</button>}
            </header>
            {pickingFrame ? <div className="cover-dock-source" ref={sourceRegion} tabIndex={-1} role="region" aria-label="选择封面画面">
              <label>来源视频<select className="field" value={selectedVideo?.artifact_id || ''} onChange={(event) => {
                if (onVideoChange) onVideoChange(event.target.value);
                else setLocalVideoId(event.target.value);
                setChosenFrame(null);
                setReselectingFrame(true);
                setError('');
              }}><option value="">选择成片</option>{videos.map((video) => <option key={video.artifact_id} value={video.artifact_id}>{candidateLabel(video)}</option>)}</select></label>
              {selectedVideo && <div className="cover-local-image">
                <input type="text" list="cover-backgrounds" className="field" placeholder="选择项目图片或输入相对路径" value={imagePath} onChange={e=>setImagePath(e.target.value)} aria-label="自选封面底图" />
                <datalist id="cover-backgrounds">{context?.local_files?.filter(p=>/\.(png|jpe?g)$/i.test(p)).map(p=><option key={p} value={p} />)}</datalist>
                <button type="button" className="btn" disabled={!imagePath.trim() || !!busy} onClick={() => void useImage()}>用作底图</button>
              </div>}
              {selectedVideo ? active && <CoverFramePicker key={selectedVideo.artifact_id} workspace={workspace} artifact={selectedVideo} selectedTimeMs={chosenTimeMs}
                onChoose={(timeMs, still) => {
                  focusWorkArea.current = true;
                  setSavedSourceFrame(null);
                  onSourceFrameChange?.(null);
                  setChosenFrame({videoId: selectedVideo.artifact_id, timeMs, still});
                  setReselectingFrame(false);
                  setError('');
                  setPreviewError('');
                  setPreviewAttempt(value => value + 1);
              }} /> : <p className="cover-dock-empty">可从时间线当前帧或下方时间线选帧开始制作。</p>}
              {context?.timeline && context.timeline.duration_frames > 0 && <div className="cover-timeline-frame-picker">
                <label htmlFor="cover-timeline-frame">时间线画面 <span>第 {timelineFrameInput + 1} 帧，共 {context.timeline.duration_frames} 帧</span></label>
                <input id="cover-timeline-frame" type="range" min={0} max={context.timeline.duration_frames - 1} step={1} value={Math.min(timelineFrameInput, context.timeline.duration_frames - 1)} disabled={timelineDirty || Boolean(busy)} onChange={event => setTimelineFrameInput(Number(event.target.value))} />
                {timelineDirty && <small role="status">时间线有未保存修改，请先保存再选帧。</small>}
                <button type="button" className="btn" disabled={timelineDirty || Boolean(busy) || !onCaptureTimelineFrame} onClick={async () => {
                  setError(''); setBusy('frame');
                  try {
                    const next = await onCaptureTimelineFrame?.(timelineFrameInput);
                    if (next) {
                      setSavedSourceFrame(next);
                      onSourceFrameChange?.(next);
                      setChosenFrame(null);
                      setReselectingFrame(false);
                      setStatus('已选取当前时间线画面。');
                    }
                  } catch (reason) {
                    setError(reason instanceof Error ? reason.message : String(reason));
                  } finally {setBusy('');}
                }}>使用此帧</button>
              </div>}
            </div> : <div className="cover-dock-preview cover-edit-preview" ref={previewRegion} tabIndex={-1} role="region" aria-label="封面画布">
            <div className="cover-canvas-fit">{previewImage ? <CoverCanvas key={frameKey} background={previewImage} revision={displayResult ? rendered?.key : undefined}
              layers={displayResult?.preview_layers || []} boxes={displayResult?.quality?.text_boxes || []}
              width={displayResult?.canvas?.width || width} height={displayResult?.canvas?.height || height} focus={focusY} focusX={focusX}
              raw={!displayResult} selected={selectedLayer === 'title' ? (lineIndex === 0 ? 'title-1' : 'title-2') : selectedLayer}
              canMove={() => !titleError && Boolean(renderResult)}
              onSelect={selectCanvasLayer} onMove={moveCanvasLayer} />
              : <div className="cover-dock-empty">{previewError ? '封面预览暂不可用' : '正在读取封面画面…'}</div>}</div>
            {titleError ? <p className="cover-preview-feedback">等待标题调整</p>
              : previewError ? <div className="cover-preview-feedback" role="alert"><span>{coverPreviewError(previewError)}</span><button type="button" className="btn" onClick={() => setPreviewAttempt(value => value + 1)}>重试预览</button></div>
              : <p className="cover-preview-feedback" role="status">{renderResult ? `${effectiveRatio} · ${width} × ${height}` : '正在更新预览…'}</p>}
            </div>}
          </div>
          <aside className="cover-inspector" aria-label="封面属性">
            <div className="segmented cover-inspector-tabs" role="group" aria-label="封面属性分类">
              <button type="button" className="segmented-item" aria-pressed={inspector === 'text'} data-active={inspector === 'text'} onClick={() => setInspector('text')}>文字</button>
              <button type="button" className="segmented-item" aria-pressed={inspector === 'picture'} data-active={inspector === 'picture'} onClick={() => setInspector('picture')}>画面</button>
            </div>
            <div className="cover-inspector-body">
              <div className="cover-dock-copy cover-copy-panel" aria-label="封面文字" hidden={inspector !== 'text'}>
                <div className="cover-title-copy">
                  <label htmlFor="cover-title">主标题</label>
                  <textarea id="cover-title" className="field" value={title} rows={2} placeholder="输入主标题"
                    aria-invalid={Boolean(titleError)} aria-describedby="cover-title-hint"
                    onFocus={() => setSelectedLayer('title')} onChange={(event) => changeTitle(event.target.value)} />
                  <small id="cover-title-hint" role={titleError ? 'alert' : undefined}>{titleError || '回车换行，最多两行'}</small>
                </div>
                <label>副标题<input className="field" value={coverDetail} maxLength={40} onFocus={() => setSelectedLayer('detail')} onChange={(event) => setDetail(event.target.value)} /></label>
                {brandAvailable && <div className="cover-brand-copy">
                  <label>品牌字<input className="field" value={styleOverrides.brand_text ?? editor?.style.brand_text ?? selectedTemplate?.signature_cn ?? ''}
                    maxLength={110} onFocus={() => setSelectedLayer('brand')}
                    onChange={event => setStyleOverrides(previous => ({...previous, brand_text: event.target.value}))} /></label>
                  {styleOverrides.brand_text !== undefined && <button type="button" className="btn" aria-label="恢复模板品牌字" title="恢复模板品牌字"
                    onClick={() => setStyleOverrides(previous => ({...previous, brand_text: undefined}))}><RotateCcw size={14} /></button>}
                </div>}
                {selectedLayer === 'title' && lineCount > 0 && <fieldset className="cover-title-lines" aria-labelledby="cover-title-layout-heading" disabled={Boolean(titleError)}>
                  <div className="cover-title-lines-heading">
                    <h4 id="cover-title-layout-heading" className={lineCount === 2 ? 'sr-only' : undefined}>逐行排版</h4>
                    {lineCount === 2 && <div className="segmented cover-line-selector" role="group" aria-label="选择标题行">
                      {[0, 1].map(index => <button key={index} type="button" className="segmented-item"
                        aria-pressed={lineIndex === index} data-active={lineIndex === index} onClick={() => setSelectedTitleLine(index)}>第 {index + 1} 行</button>)}
                    </div>}
                    <button type="button" className="btn btn-ghost cover-title-reset" disabled={!linePlacement || Object.values(linePlacement).every(value => value === undefined)}
                      onClick={() => editTitleLine(lineIndex, () => ({}))}><RotateCcw size={14} aria-hidden="true" />重置本行</button>
                  </div>
                  <div className="cover-line-alignment" role="group" aria-label={`第 ${lineIndex + 1} 行对齐`}>
                    {titleAlignments.map(({value, label, Icon}) => <button key={value} type="button" aria-pressed={lineAlign === value}
                      onClick={() => editTitleLine(lineIndex, line => ({...line, align: value, x: undefined}))}>
                      <Icon size={16} aria-hidden="true" /><span>{label}</span>
                    </button>)}
                  </div>
                  <div className="cover-line-position" role="group" aria-label={`第 ${lineIndex + 1} 行位置`}>
                    {(['x', 'y'] as const).map(axis => {
                      const label = axis === 'x' ? '横向' : '纵向';
                      const id = `cover-line-position-${axis}`;
                      return <div className="cover-line-coordinate" key={axis}>
                        <label htmlFor={id}>{label}</label>
                        <input type="number" id={id} className="field" step={1} min={axis === 'x' ? 4 : 3} max={axis === 'x' ? 96 : 92}
                          aria-label={`第 ${lineIndex + 1} 行${label}位置（百分比）`}
                          key={`${lineIndex}:${axis}:${linePlacement?.[axis]}`} defaultValue={linePlacement?.[axis]}
                          placeholder={lineBox ? String(Math.round((axis === 'x'
                            ? (lineBox.x + (lineAlign === 'left' ? 0 : lineAlign === 'right' ? lineBox.width : lineBox.width / 2)) / width
                            : lineBox.y / height) * 100)) : '自动'}
                          onBlur={event => {
                            const field = event.currentTarget;
                            if (!field.validity.valid) {
                              field.value = String(linePlacement?.[axis] ?? '');
                              return;
                            }
                            const value = field.value === '' ? undefined : field.valueAsNumber;
                            if (value !== linePlacement?.[axis]) editTitleLine(lineIndex, line => ({...line, [axis]: value}));
                          }}
                          onKeyDown={event => {if (event.key === 'Enter') event.currentTarget.blur();}} />
                        <span aria-hidden="true">%</span>
                      </div>;
                    })}
                  </div>
                </fieldset>}
                <CoverTypographyFields value={typography} defaults={editor?.typography} fonts={editor?.fonts || []} brandAvailable={brandAvailable}
                  boxes={displayResult?.quality?.text_boxes || []} selectedLayer={selectedLayer} onSelectLayer={setSelectedLayer} onChange={setTypography} />
              </div>
              <div className="cover-dock-copy" hidden={inspector !== 'picture'}>
            <label>品牌与封面样式<select className="field" value={selectedTemplate ? templateKey : ''} disabled={catalogLoading || Boolean(catalogError)} onChange={(event) => selectTemplate(event.target.value)}>
              {!selectedTemplate && <option value="" disabled hidden>{catalogLoading ? '正在读取模板…' : '原模板不可用，请重新选择'}</option>}
              {historicalTemplate && <option value={templateKey} disabled hidden>{coverTemplateLabel(historicalTemplate)}（当前工程）</option>}
              {templateOptions.map((item) => <option key={coverTemplateKey(item)} value={coverTemplateKey(item)}>{coverTemplateLabel(item)}</option>)}
            </select></label>
            {!catalogLoading && !templates.some((item) => item.pack_id) ? <button type="button" className="btn" onClick={() => setCatalogAttempt((value) => value + 1)}>刷新封面素材包</button> : null}
            {catalogWarnings.length > 0 && <details className="cover-adjustments">
              <summary>素材包提示 · {catalogWarnings.length}</summary>
              <ul className="cover-catalog-warnings">{catalogWarnings.map((warning, index) => <li key={index}>{warning}</li>)}</ul>
            </details>}
            <label>封面比例<select className="field" value={effectiveRatio} onChange={(event) => setRatio(event.target.value)}>{['3:4','9:16','1:1','16:9'].map((value) => <option key={value} value={value}>{value}</option>)}</select></label>
            <label className="cover-focus"><span>横向取景</span><input type="range" min={0} max={100} value={focusX} onChange={event => setFocusX(Number(event.target.value))} /><output>{focusX}%</output></label>
            <label className="cover-focus"><span>纵向取景</span><input type="range" min={0} max={100} value={focusY} onChange={event => setFocusY(Number(event.target.value))} /><output>{focusY}%</output></label>
            <label className="cover-plain-background"><input type="checkbox" checked={plainBackground}
              onChange={event => setTypography({...typography, plain_background: event.target.checked})} />原图底色</label>
            <CoverDecorationFields value={styleOverrides} defaults={editor?.style} hasSeal={Boolean(editor?.has_seal)} plain={plainBackground} onChange={setStyleOverrides} />
            <details className="cover-adjustments" open>
              <summary>底图调色</summary>
              <div>
                {([['brightness', '亮度'], ['contrast', '对比度'], ['saturation', '饱和度'], ['warmth', '冷暖']] as const).map(([key, label]) => (
                  <label key={key} className="cover-adjustment-row"><span>{label}</span>
                    <input aria-label={label} type="range" min={-100} max={100} step={1} value={adjustments[key] ?? 0}
                      onChange={event => setAdjustments(previous => ({...previous, [key]: Number(event.target.value)}))} />
                    <output aria-hidden="true">{adjustments[key] ?? 0}</output>
                  </label>
                ))}
                <button type="button" className="btn" disabled={!Object.values(adjustments).some(Boolean)} onClick={() => setAdjustments({})}>重置调色</button>
              </div>
            </details>
              </div>
            </div>
          </aside>
        </fieldset>
      )}
      {canOpenEditor && <footer className="delivery-actionbar cover-actionbar">
        <div className="cover-action-status" role="status">
          <span className="cover-dock-state" data-state={coverState || 'missing'}>{coverStateLabel(coverState)}</span>
          <span>{finishDelivery ? '视频已就绪，确认封面后完成导出。' : !selectedVideo && renderResult && title.trim() ? '可保存封面草稿，导出视频后继续配对。' : renderResult && !hasCurrentVideo && selectedVideo ? '确认封面需要当前版本视频。' : status}</span>
        </div>
        {coverState === 'approved' && !finishDelivery && <button type="button" className="btn" onClick={onBackToVideo}>返回导出</button>}
        <button type="button" className="btn" disabled={Boolean(busy) || !context || !selectedTemplate || !title.trim() || chosenTimeMs === null || Boolean(titleError)} onClick={() => void saveDraftOnly()}>{busy === 'draft' ? '保存中…' : '保存封面草稿'}</button>
        <button type="button" className="btn btn-primary" disabled={Boolean(busy) || deliveryBusy || !selectedVideo || pickingFrame || !hasCurrentVideo || !renderResult || !title.trim()} onClick={() => void confirmCover()}>{busy === 'confirm' ? '确认中…' : finishDelivery ? '确认封面并完成导出' : '确认封面'}</button>
      </footer>}
    </section>
  );
}

export function CoverDraftCard({workspace, projectId}: {workspace: string; projectId: string}) {
  const [title, setTitle] = useState('');
  const [detail, setDetail] = useState('');
  const [note, setNote] = useState('');
  const [videoArtifactId, setVideoArtifactId] = useState('');
  const [copyJSON, setCopyJSON] = useState('');
  const [status, setStatus] = useState('可在交付前先把已确认标题和选帧方向记在这里。');
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    let cancelled = false;
    void callCapability<any>('media.workbench.cover.context', {workspace_root: workspace, project_id: projectId}).then((result) => {
      if (cancelled) return;
      const draft = result?.cover_draft;
      setTitle(String(draft?.title || ''));
      setDetail(String(draft?.detail || ''));
      setNote(String(draft?.notes || ''));
      setVideoArtifactId(String(draft?.video_artifact_id || result?.latest_video?.artifact_id || result?.videos?.[0]?.artifact_id || ''));
      if (draft?.title) setStatus('封面草案已保存，可在交付阶段继续选帧和确认。');
    }).catch(() => undefined);
    return () => { cancelled = true; };
  }, [workspace, projectId]);

  async function saveDraft() {
    if (!title.trim()) return setStatus('请先填写主标题。');
    setSaving(true);
    try {
      await callCapability('media.workbench.cover.draft.save', {
        workspace_root: workspace, project_id: projectId, title: title.trim(), detail: detail.trim(),
        note: note.trim(), artifact_id: videoArtifactId || undefined,
      });
      setStatus('封面草案已保存；最终封面仍在交付阶段从纯净成片生成。');
    } catch (reason) {
      setStatus(reason instanceof Error ? reason.message : String(reason));
    } finally { setSaving(false); }
  }

  function importConfirmedCopy() {
    try {
      const copy = parseConfirmedCoverCopy(copyJSON);
      setTitle(copy.title);
      setDetail(copy.detail);
      setStatus(`已读取候选 ${copy.candidate}；确认标题与选帧方向后保存草案。`);
    } catch (reason) {
      setStatus(reason instanceof Error ? reason.message : String(reason));
    }
  }

  return (
    <details className="cover-draft-card">
      <summary><span>封面草案</span><small>{title ? `${title} · 已记录` : '先确定标题与画面方向'}</small></summary>
      <div className="cover-draft-fields">
        <div className="cover-draft-import">
          <label>已确认 cover-copy.v1<textarea value={copyJSON} rows={2} placeholder="粘贴封面标题助手确认后输出的 JSON" onChange={(event) => setCopyJSON(event.target.value)} /></label>
          <button type="button" className="btn" disabled={!copyJSON.trim()} onClick={importConfirmedCopy}>导入已确认文案</button>
        </div>
        <label>主标题<input className="field" maxLength={30} value={title} onChange={(event) => setTitle(event.target.value)} placeholder="输入已确认标题" /></label>
        <label>副标题<input className="field" maxLength={40} value={detail} onChange={(event) => setDetail(event.target.value)} /></label>
        <label className="cover-draft-note">选帧备注<input className="field" maxLength={200} value={note} onChange={(event) => setNote(event.target.value)} placeholder="例如：选麦田远景，标题区留出天空" /></label>
        <button type="button" className="btn" disabled={saving || !title.trim()} onClick={() => void saveDraft()}>{saving ? '保存中…' : '保存封面草案'}</button>
      </div>
      <p>{status}</p>
    </details>
  );
}
