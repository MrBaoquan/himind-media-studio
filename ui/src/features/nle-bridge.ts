import {callCapability} from '../api/capability';
import {davinciProbeFromMcp, davinciRenderSpecification, parseMcpTextPayload, type DavinciProbe, type NleHandoffResult} from '../utils/davinci-nle';

export async function probeDavinciResolve(): Promise<DavinciProbe> {
  try {
    const result = await callCapability<Record<string, unknown>>('mcp.davinci_resolve.get_resolve_status', {});
    return davinciProbeFromMcp(result);
  } catch (reason) {
    return {
      available: false,
      running: false,
      version: '',
      error: reason instanceof Error ? reason.message : String(reason),
    };
  }
}

export async function prepareDavinciHandoff(input: {
  workspace: string;
  projectId: string;
  sessionId?: string;
  expectedRevision?: number;
  expectedTimelineSHA256?: string;
}): Promise<NleHandoffResult> {
  return callCapability<NleHandoffResult>('media.workbench.nle.handoff.prepare', {
    workspace_root: input.workspace,
    project_id: input.projectId,
    adapter: 'davinci-resolve',
    ...(input.sessionId ? {session_id: input.sessionId} : {}),
    ...(input.expectedRevision ? {expected_revision: input.expectedRevision} : {}),
    ...(input.expectedTimelineSHA256 ? {expected_timeline_sha256: input.expectedTimelineSHA256} : {}),
  });
}
export type HandoffValidation = {state: 'ready' | 'blocked'; blockers: string[]};

export async function validateDavinciHandoff(input: {workspace: string; projectId: string; handoff: NleHandoffResult}): Promise<HandoffValidation> {
  if (!input.handoff.manifest_sha256) throw new Error('精剪包缺少清单指纹，请重新准备精剪包。');
  return callCapability<HandoffValidation>('media.workbench.nle.handoff.validate', {
    workspace_root: input.workspace, project_id: input.projectId, path: input.handoff.manifest_path,
    session_id: input.handoff.session_id, expected_revision: input.handoff.timeline_revision,
    expected_timeline_sha256: input.handoff.timeline_sha256, expected_manifest_sha256: input.handoff.manifest_sha256,
  });
}

export type DavinciSendResult = {
  state: 'ready' | 'blocked' | 'existing';
  code: string;
  message: string;
  project_name: string;
  timeline_name: string;
  imported_media_count: number;
  error_detail: string;
};

export const DAVINCI_SEND_SCRIPT_VERSION = '3';

function utf8Hex(value: string) {
  return Array.from(new TextEncoder().encode(value)).map((byte) => byte.toString(16).padStart(2, '0')).join('');
}

function decodeHex(value: string) {
  try {
    const bytes = new Uint8Array(value.match(/.{2}/g)?.map((part) => parseInt(part, 16)) ?? []);
    return new TextDecoder().decode(bytes);
  } catch {
    return '';
  }
}

function resolveSafeProjectName(projectName: string, sessionId: string) {
  const clean = projectName.replace(/[\\/:*?"<>|]/g, ' ').replace(/\s+/g, ' ').trim().slice(0, 54) || 'HiMind Project';
  return clean + ' [HIMD-' + sessionId.slice(-8) + ']';
}

function sendResultMessage(code: string) {
  if (code === 'IMPORTED') return 'Resolve 项目与时间线已创建。';
  if (code === 'PROJECT_EXISTS') return 'Resolve 项目已存在，未覆盖。';
  if (code === 'PROJECT_EXISTS_NOT_CURRENT') return 'Resolve 项目已存在，但当前未打开该项目；请先在 Resolve 中打开后再继续。';
  if (code === 'PROJECT_CREATE_FAILED') return 'Resolve 未能创建项目。';
  if (code === 'TIMELINE_IMPORT_FAILED') return 'Resolve 未能导入 FCPXML 时间线。';
  if (code === 'IMPORT_TIMEOUT_UNVERIFIED') return 'FCPXML 导入超时，Resolve 状态尚未确认。';
  return 'Resolve 脚本执行失败。';
}

type ResolveScriptResponse = {result?: Record<string, unknown>; error?: string};

async function invokeResolveScript(script: string, timeout: number): Promise<ResolveScriptResponse> {
  const response = await callCapability<Record<string, unknown>>('mcp.davinci_resolve.run_script', {script, timeout});
  return parseMcpTextPayload<ResolveScriptResponse>(response) ?? {error: 'Resolve 返回了无法识别的结果。'};
}

export async function sendHandoffToDavinci(handoff: NleHandoffResult): Promise<DavinciSendResult> {
  if (handoff.state !== 'ready') throw new Error('精剪包未通过校验，不能发送到 Resolve。');
  const projectName = resolveSafeProjectName(handoff.project_name, handoff.session_id);
  const timelineName = projectName + ' Timeline';
  const projectHex = JSON.stringify(utf8Hex(projectName));
  const timelineHex = JSON.stringify(utf8Hex(timelineName));
  const fcpxmlHex = JSON.stringify(utf8Hex(handoff.fcpxml_path_absolute));
  const mediaCount = handoff.media_absolute_paths.length;

  const createScript = [
    'project_name = bytes.fromhex(' + projectHex + ').decode("utf-8")',
    'try:',
    '    project_manager = resolve.GetProjectManager()',
    '    existing = project_manager.GetProjectListInCurrentFolder() or []',
    '    if project_name in existing:',
    '        current = project_manager.GetCurrentProject()',
    '        if current and current.GetName() == project_name:',
    '            result = {"state": "existing", "code": "PROJECT_EXISTS"}',
    '        else:',
    '            result = {"state": "blocked", "code": "PROJECT_EXISTS_NOT_CURRENT"}',
    '    else:',
    '        project = project_manager.CreateProject(project_name)',
    '        result = {"state": "ready", "code": "CREATED"} if project else {"state": "blocked", "code": "PROJECT_CREATE_FAILED"}',
    'except Exception as exc:',
    '    result = {"state": "blocked", "code": "RESOLVE_SCRIPT_FAILED", "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const created = await invokeResolveScript(createScript, 30);
  const createData = created.result;
  if (!createData?.state) {
    return {state: 'blocked', code: 'RESOLVE_SCRIPT_FAILED', message: sendResultMessage('RESOLVE_SCRIPT_FAILED'), project_name: projectName, timeline_name: '', imported_media_count: 0, error_detail: created.error || ''};
  }
  if (createData.state === 'existing') {
    return {state: 'existing', code: 'PROJECT_EXISTS', message: sendResultMessage('PROJECT_EXISTS'), project_name: projectName, timeline_name: timelineName, imported_media_count: mediaCount, error_detail: ''};
  }
  if (createData.state !== 'ready') {
    return {state: 'blocked', code: String(createData.code || 'PROJECT_CREATE_FAILED'), message: sendResultMessage(String(createData.code || 'PROJECT_CREATE_FAILED')), project_name: projectName, timeline_name: '', imported_media_count: 0, error_detail: String(createData.error_hex ? decodeHex(String(createData.error_hex)) : '')};
  }

  const importScript = [
    'timeline_name = bytes.fromhex(' + timelineHex + ').decode("utf-8")',
    'fcpxml_path = bytes.fromhex(' + fcpxmlHex + ').decode("utf-8")',
    'try:',
    '    project = resolve.GetProjectManager().GetCurrentProject()',
    '    timeline = project.GetMediaPool().ImportTimelineFromFile(fcpxml_path, {"timelineName": timeline_name, "importSourceClips": True})',
    '    result = {"state": "ready", "code": "IMPORTED"} if timeline else {"state": "blocked", "code": "TIMELINE_IMPORT_FAILED"}',
    'except Exception as exc:',
    '    result = {"state": "blocked", "code": "RESOLVE_SCRIPT_FAILED", "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const imported = await invokeResolveScript(importScript, 60);

  const verifyScript = [
    'project_hex = ' + projectHex,
    'timeline_hex = ' + timelineHex,
    'try:',
    '    project_manager = resolve.GetProjectManager()',
    '    project = project_manager.GetCurrentProject()',
    '    timeline = project.GetCurrentTimeline() if project else None',
    '    project_name = project.GetName() if project else ""',
    '    timeline_name = timeline.GetName() if timeline else ""',
    '    end_frame = timeline.GetEndFrame() if timeline else -1',
    '    result = {"state": "ready" if project_name == bytes.fromhex(project_hex).decode("utf-8") and timeline_name == bytes.fromhex(timeline_hex).decode("utf-8") and end_frame > 0 else "blocked", "code": "IMPORTED" if project_name == bytes.fromhex(project_hex).decode("utf-8") and timeline_name == bytes.fromhex(timeline_hex).decode("utf-8") and end_frame > 0 else "IMPORT_TIMEOUT_UNVERIFIED", "end_frame": end_frame}',
    'except Exception as exc:',
    '    result = {"state": "blocked", "code": "RESOLVE_SCRIPT_FAILED", "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const verified = await invokeResolveScript(verifyScript, 30);
  const verifyData = verified.result;
  if (verifyData?.state === 'ready') {
    return {state: 'ready', code: 'IMPORTED', message: sendResultMessage('IMPORTED'), project_name: projectName, timeline_name: timelineName, imported_media_count: mediaCount, error_detail: ''};
  }
  const errorDetail = imported.error || verified.error || String(verifyData?.error_hex ? decodeHex(String(verifyData.error_hex)) : '');
  return {state: 'blocked', code: String(verifyData?.code || 'IMPORT_TIMEOUT_UNVERIFIED'), message: sendResultMessage(String(verifyData?.code || 'IMPORT_TIMEOUT_UNVERIFIED')), project_name: projectName, timeline_name: '', imported_media_count: 0, error_detail: errorDetail};
}
export type DavinciRenderResult = {
  state: 'ready' | 'blocked';
  code: string;
  message: string;
  job_id: string;
  output_path: string;
  progress: number;
  elapsed_ms: number;
  error_detail: string;
};

export const DAVINCI_RENDER_SCRIPT_VERSION = '2';

export async function renderDavinciTimeline(input: {
  handoff: NleHandoffResult;
  sent: DavinciSendResult;
  onProgress?: (progress: number, status: string) => void;
}): Promise<DavinciRenderResult> {
  const {handoff, sent, onProgress} = input;
  if ((sent.state !== 'ready' && sent.state !== 'existing') || !sent.timeline_name) throw new Error('先创建或打开 Resolve 项目与时间线，再开始渲染。');
  const specification = davinciRenderSpecification(handoff);
  if (!specification) throw new Error('精剪包画面或帧率无效，请重新准备精剪包。');
  const projectName = sent.project_name;
  const timelineName = sent.timeline_name;
  const targetDir = handoff.renders_dir_absolute;
  const customName = 'himind-' + handoff.session_id;
  const queueScript = [
    'project_name = bytes.fromhex(' + JSON.stringify(utf8Hex(projectName)) + ').decode("utf-8")',
    'timeline_name = bytes.fromhex(' + JSON.stringify(utf8Hex(timelineName)) + ').decode("utf-8")',
    'target_dir = bytes.fromhex(' + JSON.stringify(utf8Hex(targetDir)) + ').decode("utf-8")',
    'custom_name = bytes.fromhex(' + JSON.stringify(utf8Hex(customName)) + ').decode("utf-8")',
    'try:',
    '    project = resolve.GetProjectManager().GetCurrentProject()',
    '    timeline = project.GetCurrentTimeline() if project else None',
    '    if not project or project.GetName() != project_name or not timeline or timeline.GetName() != timeline_name:',
    '        result = {"state": "blocked", "code": "WRONG_RESOLVE_CONTEXT"}',
    '    else:',
    '        format_ok = project.SetCurrentRenderFormatAndCodec("MP4", "H264")',
    '        mode_ok = project.SetCurrentRenderMode(1)',
    '        settings_ok = project.SetRenderSettings({',
    '            "SelectAllFrames": True,',
    '            "TargetDir": target_dir,',
    '            "CustomName": custom_name,',
    '            "ExportVideo": True,',
    '            "ExportAudio": True,',
    '            "FormatWidth": ' + String(specification.width) + ',',
    '            "FormatHeight": ' + String(specification.height) + ',',
    '            "FrameRate": ' + String(specification.frameRate) + ',',
    '            "PixelAspectRatio": "square",',
    '            "AudioCodec": "aac",',
    '            "AudioSampleRate": 48000,',
    '            "AudioBitDepth": 16,',
    '            "NetworkOptimization": True',
    '        })',
    '        job_id = project.AddRenderJob() if format_ok and mode_ok and settings_ok else ""',
    '        jobs = project.GetRenderJobList() or []',
    '        info = next((item for item in jobs if item.get("JobId") == job_id), {})',
    '        output_name = info.get("OutputFilename", "")',
    '        result = {"state": "ready" if job_id else "blocked", "code": "QUEUED" if job_id else "RENDER_QUEUE_FAILED", "job_id": job_id, "output_name_hex": output_name.encode("utf-8").hex() if output_name else "", "format_ok": bool(format_ok), "mode_ok": bool(mode_ok), "settings_ok": bool(settings_ok)}',
    'except Exception as exc:',
    '    result = {"state": "blocked", "code": "RESOLVE_SCRIPT_FAILED", "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const queued = await invokeResolveScript(queueScript, 30);
  const queueData = queued.result;
  if (queueData?.state !== 'ready') {
    return {state: 'blocked', code: String(queueData?.code || 'RENDER_QUEUE_FAILED'), message: 'Resolve 未能加入渲染队列。', job_id: '', output_path: '', progress: 0, elapsed_ms: 0, error_detail: queued.error || String(queueData?.error_hex ? decodeHex(String(queueData.error_hex)) : '')};
  }
  const jobID = String(queueData.job_id || '');
  const outputName = decodeHex(String(queueData.output_name_hex || ''));
  if (!jobID || !outputName) {
    return {state: 'blocked', code: 'RENDER_JOB_NOT_RETURNED', message: 'Resolve 没有返回渲染任务或输出文件名。', job_id: jobID, output_path: '', progress: 0, elapsed_ms: 0, error_detail: ''};
  }
  const startScript = [
    'job_id = bytes.fromhex(' + JSON.stringify(utf8Hex(jobID)) + ').decode("utf-8")',
    'try:',
    '    project = resolve.GetProjectManager().GetCurrentProject()',
    '    started = project.StartRendering([job_id]) if project else False',
    '    result = {"state": "ready" if started else "blocked", "code": "STARTED" if started else "RENDER_START_FAILED"}',
    'except Exception as exc:',
    '    result = {"state": "blocked", "code": "RESOLVE_SCRIPT_FAILED", "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const started = await invokeResolveScript(startScript, 30);
  if (started.result?.state !== 'ready') {
    return {state: 'blocked', code: String(started.result?.code || 'RENDER_START_FAILED'), message: 'Resolve 未能开始渲染。', job_id: jobID, output_path: '', progress: 0, elapsed_ms: 0, error_detail: started.error || String(started.result?.error_hex ? decodeHex(String(started.result.error_hex)) : '')};
  }
  const statusScript = [
    'job_id = bytes.fromhex(' + JSON.stringify(utf8Hex(jobID)) + ').decode("utf-8")',
    'try:',
    '    project = resolve.GetProjectManager().GetCurrentProject()',
    '    status = project.GetRenderJobStatus(job_id) if project else {}',
    '    error = status.get("Error", "")',
    '    result = {"status": status.get("JobStatus", ""), "percent": status.get("CompletionPercentage", 0), "elapsed_ms": status.get("TimeTakenToRenderInMs", 0), "error_hex": error.encode("utf-8", "backslashreplace").hex() if error else ""}',
    'except Exception as exc:',
    '    result = {"status": "Failed", "percent": 0, "elapsed_ms": 0, "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const startedAt = Date.now();
  let lastStatus = 'Rendering';
  let lastProgress = 0;
  for (let attempt = 0; attempt < 300; attempt += 1) {
    await new Promise((resolve) => window.setTimeout(resolve, 2000));
    const statusResponse = await invokeResolveScript(statusScript, 30);
    const data = statusResponse.result;
    if (!data?.status) {
      return {state: 'blocked', code: 'RENDER_STATUS_UNAVAILABLE', message: '无法读取 Resolve 渲染状态。', job_id: jobID, output_path: '', progress: lastProgress, elapsed_ms: Date.now() - startedAt, error_detail: statusResponse.error || ''};
    }
    lastStatus = String(data.status);
    lastProgress = Number(data.percent) || 0;
    onProgress?.(lastProgress, lastStatus);
    if (lastStatus === 'Complete') {
      return {state: 'ready', code: 'RENDERED', message: 'Resolve 渲染完成。', job_id: jobID, output_path: targetDir.replace(/[\\/]+$/, '') + '\\' + outputName, progress: 100, elapsed_ms: Number(data.elapsed_ms) || Date.now() - startedAt, error_detail: ''};
    }
    if (['Failed', 'Cancelled', 'Background Render Cancelled', 'Remote Render Cancelled'].includes(lastStatus)) {
      return {state: 'blocked', code: 'RENDER_FAILED', message: 'Resolve 渲染失败或已取消。', job_id: jobID, output_path: '', progress: lastProgress, elapsed_ms: Number(data.elapsed_ms) || Date.now() - startedAt, error_detail: String(data.error_hex ? decodeHex(String(data.error_hex)) : lastStatus)};
    }
  }
  return {state: 'blocked', code: 'RENDER_TIMEOUT', message: 'Resolve 渲染等待超时。', job_id: jobID, output_path: '', progress: lastProgress, elapsed_ms: Date.now() - startedAt, error_detail: lastStatus};
}
export type DavinciRoundtripResult = {
  state: 'ready' | 'blocked';
  code: string;
  message: string;
  otio_path: string;
  revision: number;
  base_revision: number;
  base_timeline_sha256: string;
  timeline_sha256: string;
  clip_count: number;
  marker_count: number;
  warnings: string[];
  manifest_path: string;
  timeline?: Record<string, unknown>;
};

export const DAVINCI_ROUNDTRIP_SCRIPT_VERSION = '1';

export async function roundtripDavinciTimeline(input: {
  workspace: string;
  projectId: string;
  handoff: NleHandoffResult;
  sent: DavinciSendResult;
}): Promise<DavinciRoundtripResult> {
  const {workspace, projectId, handoff, sent} = input;
  if ((sent.state !== 'ready' && sent.state !== 'existing') || !sent.timeline_name) throw new Error('先创建或打开 Resolve 项目与时间线，再回导。');
  const otioPath = handoff.roundtrip_dir_absolute.replace(/[\\/]+$/, '') + '\\resolve-roundtrip-' + handoff.session_id + '.otio';
  const exportScript = [
    'project_name = bytes.fromhex(' + JSON.stringify(utf8Hex(sent.project_name)) + ').decode("utf-8")',
    'timeline_name = bytes.fromhex(' + JSON.stringify(utf8Hex(sent.timeline_name)) + ').decode("utf-8")',
    'otio_path = bytes.fromhex(' + JSON.stringify(utf8Hex(otioPath)) + ').decode("utf-8")',
    'try:',
    '    project = resolve.GetProjectManager().GetCurrentProject()',
    '    timeline = project.GetCurrentTimeline() if project else None',
    '    if not project or project.GetName() != project_name or not timeline or timeline.GetName() != timeline_name:',
    '        result = {"state": "blocked", "code": "WRONG_RESOLVE_CONTEXT"}',
    '    else:',
    '        exported = timeline.Export(otio_path, resolve.EXPORT_OTIO, resolve.EXPORT_NONE)',
    '        result = {"state": "ready" if exported else "blocked", "code": "EXPORTED" if exported else "OTIO_EXPORT_FAILED"}',
    'except Exception as exc:',
    '    result = {"state": "blocked", "code": "RESOLVE_SCRIPT_FAILED", "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const exported = await invokeResolveScript(exportScript, 60);
  if (exported.result?.state !== 'ready') {
    return {state: 'blocked', code: String(exported.result?.code || 'OTIO_EXPORT_FAILED'), message: 'Resolve 未能导出 OTIO。', otio_path: otioPath, revision: 0, base_revision: 0, base_timeline_sha256: '', timeline_sha256: '', clip_count: 0, marker_count: 0, warnings: [], manifest_path: ''};
  }
  const imported = await callCapability<Omit<DavinciRoundtripResult, 'state' | 'code' | 'message' | 'otio_path'> & {state: 'ready' | 'blocked'; ok?: boolean; blockers?: string[]}>('media.workbench.nle.roundtrip.apply', {
    workspace_root: workspace,
    project_id: projectId,
    otio_path: otioPath,
    expected_revision: handoff.timeline_revision,
    expected_timeline_sha256: handoff.timeline_sha256,
    session_id: handoff.session_id,
  });
  if (imported.state !== 'ready') {
    return {state: 'blocked', code: 'ROUNDTRIP_IMPORT_FAILED', message: (imported.blockers || []).join('；') || 'OTIO 回导失败。', otio_path: otioPath, revision: 0, base_revision: handoff.timeline_revision, base_timeline_sha256: handoff.timeline_sha256, timeline_sha256: '', clip_count: 0, marker_count: 0, warnings: [], manifest_path: ''};
  }
  return {...imported, state: 'ready', code: 'ROUNDTRIPPED', message: 'Resolve 修改已回导为新的时间线版本。', otio_path: otioPath};
}

export type DavinciQAResult = {
  state: 'ready' | 'blocked';
  ok: boolean;
  session_id: string;
  report_path: string;
  report_sha256: string;
  timeline_revision: number;
  timeline_sha256: string;
  files: Array<{kind: string; mime_type: string; path: string; bytes: number; sha256: string}>;
  blockers?: string[];
  thumbnails_data_url: string;
  frame_data_url: string;
  grade_payload: Record<string, unknown>;
};

type McpImageBlock = {type?: string; data?: string; mimeType?: string};
type McpContentResult = {content?: Array<McpImageBlock & {text?: string}>; isError?: boolean};

function mcpImageDataUrl(result: unknown, label: string) {
  const blocks = Array.isArray((result as McpContentResult | null)?.content) ? (result as McpContentResult).content ?? [] : [];
  const image = blocks.find((block) => block?.type === 'image' && String(block.data ?? '').trim());
  const mime = String(image?.mimeType ?? '').trim();
  const data = String(image?.data ?? '').trim();
  if (!image || !/^image\/(jpeg|png|webp)$/.test(mime) || !data) throw new Error(`${label}没有返回可用图像。`);
  return {dataUrl: `data:${mime};base64,${data}`, mime, data};
}

function mcpText(result: unknown) {
  const blocks = Array.isArray((result as McpContentResult | null)?.content) ? (result as McpContentResult).content ?? [] : [];
  return blocks.filter((block) => block?.type === 'text').map((block) => String(block.text ?? '')).join('\n').trim();
}

export async function captureDavinciQA(input: {
  workspace: string;
  projectId: string;
  handoff: NleHandoffResult;
  sent: DavinciSendResult;
}): Promise<DavinciQAResult> {
  const {workspace, projectId, handoff, sent} = input;
  if (handoff.state !== 'ready' || (sent.state !== 'ready' && sent.state !== 'existing') || !sent.timeline_name) throw new Error('先创建或打开 Resolve 时间线，再采集画面检查证据。');
  const thumbnailsResult = await callCapability<Record<string, unknown>>('mcp.davinci_resolve.get_thumbnails', {source: 'timeline', count: 4, max_dimension: 1200});
  const thumbnails = mcpImageDataUrl(thumbnailsResult, '时间线缩略图');
  const frameResult = await callCapability<Record<string, unknown>>('mcp.davinci_resolve.get_image', {source: 'timeline', max_dimension: 1600});
  const frame = mcpImageDataUrl(frameResult, '当前帧');
  const gradeResult = await callCapability<Record<string, unknown>>('mcp.davinci_resolve.describe_grade', {source: 'timeline'});
  const gradeText = mcpText(gradeResult);
  const parsedGrade = parseMcpTextPayload<Record<string, unknown>>(gradeResult);
  const gradePayload = parsedGrade ?? {raw_text: gradeText};
  const summary = [mcpText(thumbnailsResult), mcpText(frameResult)].filter(Boolean).join(' | ').slice(0, 4000) || 'Resolve 时间线缩略图与当前帧画面证据。';
  const recorded = await callCapability<Omit<DavinciQAResult, 'thumbnails_data_url' | 'frame_data_url' | 'grade_payload'>>('media.workbench.nle.qa.record', {
    workspace_root: workspace,
    project_id: projectId,
    session_id: handoff.session_id,
    expected_revision: handoff.timeline_revision,
    expected_timeline_sha256: handoff.timeline_sha256,
    thumbnails_base64: thumbnails.data,
    thumbnail_mime: thumbnails.mime,
    frame_base64: frame.data,
    frame_mime: frame.mime,
    qa_summary: summary,
    grade_payload: gradePayload,
  });
  return {
    ...recorded,
    thumbnails_data_url: thumbnails.dataUrl,
    frame_data_url: frame.dataUrl,
    grade_payload: gradePayload,
  };
}
export const DAVINCI_CANCEL_SCRIPT_VERSION = '1';

export async function cancelDavinciRender(sent: DavinciSendResult): Promise<{state: 'ready' | 'blocked'; code: string; message: string; error_detail: string}> {
  if ((sent.state !== 'ready' && sent.state !== 'existing') || !sent.timeline_name) throw new Error('没有可停止的 Resolve 渲染任务。');
  const cancelScript = [
    'project_name = bytes.fromhex(' + JSON.stringify(utf8Hex(sent.project_name)) + ').decode("utf-8")',
    'timeline_name = bytes.fromhex(' + JSON.stringify(utf8Hex(sent.timeline_name)) + ').decode("utf-8")',
    'try:',
    '    project = resolve.GetProjectManager().GetCurrentProject()',
    '    timeline = project.GetCurrentTimeline() if project else None',
    '    if not project or project.GetName() != project_name or not timeline or timeline.GetName() != timeline_name:',
    '        result = {"state": "blocked", "code": "WRONG_RESOLVE_CONTEXT"}',
    '    else:',
    '        project.StopRendering()',
    '        result = {"state": "ready", "code": "STOP_REQUESTED"}',
    'except Exception as exc:',
    '    result = {"state": "blocked", "code": "RESOLVE_SCRIPT_FAILED", "error_type": type(exc).__name__, "error_hex": str(exc).encode("utf-8", "backslashreplace").hex()}',
  ].join('\n');
  const response = await invokeResolveScript(cancelScript, 30);
  const data = response.result;
  if (data?.state !== 'ready') {
    return {
      state: 'blocked',
      code: String(data?.code || 'RENDER_STOP_FAILED'),
      message: data?.code === 'WRONG_RESOLVE_CONTEXT' ? '当前 Resolve 工程已变化，未停止渲染。' : 'Resolve 未能停止渲染。',
      error_detail: response.error || String(data?.error_hex ? decodeHex(String(data.error_hex)) : ''),
    };
  }
  return {state: 'ready', code: 'STOP_REQUESTED', message: '已请求 Resolve 停止渲染。', error_detail: ''};
}
