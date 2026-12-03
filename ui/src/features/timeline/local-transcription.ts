import type {PreparedRecognition, RecognitionProvider} from './transcription';

export type LocalRecognitionRuntime = {ready?: boolean; binary_installed?: boolean; ffmpeg_available?: boolean; installed_models?: string[]; job_mode?: string};
export type LocalRecognitionModels = {models?: Array<{id: string; installed?: boolean; multilingual?: boolean}>};
export type LocalRecognitionJob = {id: string; kind: string; input: string; model: string; language?: string; status: string; stage?: string; error?: string; result?: Record<string, unknown>};
export type LocalRecognitionReference = {id: string; model: string; language: string};

const modelID = (value: unknown): value is string => typeof value === 'string' && /^[a-zA-Z0-9._-]{1,40}$/.test(value);
export const localJobID = (value: unknown): value is string => typeof value === 'string' && /^[a-zA-Z0-9_-]{1,64}$/.test(value);
export const localJobActive = (job: LocalRecognitionJob) => job.status === 'queued' || job.status === 'running';

export function localRecognitionProviders(runtime: LocalRecognitionRuntime, catalog: LocalRecognitionModels): RecognitionProvider[] {
  if (!runtime.ready || !runtime.binary_installed || !runtime.ffmpeg_available || runtime.job_mode !== 'detached-worker-v1') return [];
  const installed = new Set(runtime.installed_models ?? []);
  return (catalog.models ?? []).filter(model => modelID(model.id) && model.installed && model.multilingual && installed.has(model.id))
    .map(model => ({key: JSON.stringify(['local:whisper', model.id]), kind: 'local' as const, service: 'local:whisper', model: model.id, name: `本机 Whisper · ${model.id}`, pricingKnown: true}));
}

export function readLocalJobReference(value: unknown): value is LocalRecognitionReference {
  if (!value || typeof value !== 'object') return false;
  const job = value as LocalRecognitionReference;
  return localJobID(job.id) && modelID(job.model) && typeof job.language === 'string' && /^[a-zA-Z-]{0,16}$/.test(job.language);
}

/** Bind persisted job IDs to the prepared audio; never import another project's result. */
export function checkedLocalJob(value: unknown, source: PreparedRecognition, expected: Omit<LocalRecognitionReference, 'id'> & {id?: string}): LocalRecognitionJob {
  const job = value as LocalRecognitionJob | null;
  const pathKey = (path: string) => path.replaceAll('\\', '/').toLowerCase();
  if (!job || !localJobID(job.id) || (expected.id && job.id !== expected.id) || job.kind !== 'transcribe' || typeof job.input !== 'string' || pathKey(job.input) !== pathKey(source.file) || job.model !== expected.model || (job.language ?? '') !== expected.language || !['queued', 'running', 'completed', 'failed', 'cancelled'].includes(job.status)) {
    throw new Error('本机识别作业与当前音频不一致，未读取结果。');
  }
  return job;
}

/** Keep actual millisecond timing. Provider-classified music markers never become captions. */
export function localRecognitionResult(job: LocalRecognitionJob): Record<string, unknown> {
  if (job.status !== 'completed' || !job.result || typeof job.result !== 'object' || Array.isArray(job.result)) throw new Error('本机识别尚未成功。');
  const result = job.result;
  if (result.placeholder_only === true) return {state: 'ready', segments: [], text: ''};
  if (!Array.isArray(result.content_segments) || result.content_segments.length > 2000) throw new Error('本机识别结果缺少有效段落，未生成字幕。');
  const segments = result.content_segments.map((value: unknown, index: number) => {
    const segment = value as {start_ms?: unknown; end_ms?: unknown; text?: unknown} | null;
    if (!segment || !Number.isSafeInteger(segment.start_ms) || !Number.isSafeInteger(segment.end_ms) || (segment.start_ms as number) < 0 || (segment.end_ms as number) <= (segment.start_ms as number) || typeof segment.text !== 'string' || !segment.text.trim() || segment.text.length > 10000) throw new Error(`本机识别第 ${index + 1} 条时间码或文字无效，未生成字幕。`);
    return {start: (segment.start_ms as number) / 1000, end: (segment.end_ms as number) / 1000, text: segment.text.trim()};
  });
  return {state: 'ready', segments, text: segments.map(segment => segment.text).join(' ')};
}

export function localRecognitionStage(job: LocalRecognitionJob): string {
  if (job.status === 'queued') return '等待本机识别';
  if (job.status === 'completed') return '本机识别完成';
  if (job.status === 'failed') return '本机识别失败';
  if (job.status === 'cancelled') return '本机识别已停止';
  return job.stage === 'extracting-audio' ? '正在准备本机识别音频' : '正在本机识别';
}
