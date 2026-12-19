import {useCallback, useEffect, useMemo, useState} from 'react';
import {AlertTriangle, Captions, Download, Mic2, RefreshCw, ShieldCheck, Volume2} from 'lucide-react';
import {bytesToBlob, callCapability, readPreviewFile} from '../api/capability';
import {friendlyError, humanizeQualityStatus} from '../utils/userFacing';

export interface AudioVoicePack {
  id: string;
  name: string;
  language: string;
  quality?: string;
  license: string;
  license_url?: string;
  commercial_use: boolean;
  demo_only?: boolean;
  available: boolean;
  note?: string;
}

export interface AudioRuntimeStatus {
  id: string;
  version: string;
  installed: boolean;
  path?: string;
  executable?: string;
  license: string;
  voices: AudioVoicePack[];
  missing?: string[];
  next?: string;
}

export interface AudioCatalogProvider {
  id: string;
  name: string;
  available: boolean;
  network: boolean;
  offline?: boolean;
  license?: string;
  note?: string;
  runtime?: AudioRuntimeStatus;
  adapter?: string;
  service_id?: string;
  model?: string;
  features?: string[];
}

export interface AgentVoice {
  id: string;
  voice_model_id: string;
  title?: string;
  description?: string;
  languages?: string[];
  tags?: string[];
  visibility?: string;
  licensed?: boolean;
  cover_image?: string;
  samples?: any[];
}

export interface AudioCatalog {
  providers: AudioCatalogProvider[];
  voices: Array<{name: string; culture: string; gender?: string; default?: boolean}>;
  bgm_presets: Array<{id: string; name: string; description?: string; mood?: string[]; license: string; loop?: boolean}>;
  defaults: {provider: string; voice: string; rate: number; volume: number; bgm_preset: string; voice_gain_db: number; bgm_gain_db: number; ducking: boolean};
  warnings?: string[];
}

export interface AudioQA {
  ok: boolean;
  status: string;
  duration_seconds: number;
  expected_duration_seconds?: number;
  integrated_lufs?: number;
  true_peak_dbtp?: number;
  max_volume_db?: number;
  warnings?: string[];
  blockers?: string[];
}

export interface AudioManifest {
  version: string;
  creative_id: string;
  project_id?: string;
  voice_provider: string;
  voice: string;
  voice_license?: string;
  commercial_voice?: boolean;
  rate: number;
  bgm_preset: string;
  bgm_gain_db: number;
  voice_gain_db: number;
  ducking: boolean;
  duration_seconds: number;
  clips: Array<{beat_id: string; text: string; path: string; voice: string; duration_seconds: number; effective_duration_seconds: number; tempo?: number; license?: string}>;
  subtitles: Array<{start: number; end: number; text: string; beat_id?: string}>;
  bgm?: {id: string; name: string; license: string; duration_seconds: number};
  mix_path: string;
  qa?: AudioQA;
  voice_profiles?: Record<string, {
    name?: string;
    provider?: string;
    voice?: string;
    license?: string;
    commercial_use?: boolean;
  }>;
  source?: string;
}

interface AudioPanelProps {
  workspace: string;
  creativeId: string;
  projectId?: string;
  durationSeconds: number;
  onNotice?: (message: string) => void;
  onError?: (message: string) => void;
}

function Panel({title, icon: Icon, children, actions}: {title: string; icon: any; children: any; actions?: any}) {
  return (
    <section className="panel">
      <div className="panel-head">
        <Icon size={12} style={{color: 'var(--accent)'}} />
        <span className="text-[11px] font-semibold">{title}</span>
        <div className="ml-auto flex items-center gap-1">{actions}</div>
      </div>
      <div className="panel-body space-y-3">{children}</div>
    </section>
  );
}

function DataRow({label, value, tone}: {label: string; value: any; tone?: 'ok' | 'warn' | 'bad'}) {
  const color = tone === 'bad' ? 'var(--danger)' : tone === 'warn' ? 'var(--warn)' : 'var(--fg)';
  return (
    <div className="flex items-center justify-between gap-3 text-[11px]">
      <span style={{color: 'var(--fg-dim)'}}>{label}</span>
      <span className="truncate font-mono" style={{color, maxWidth: 360}} title={String(value ?? '')}>{String(value ?? '—')}</span>
    </div>
  );
}

export function AudioPanel({workspace, creativeId, projectId, durationSeconds, onNotice, onError}: AudioPanelProps) {
  const [catalog, setCatalog] = useState<AudioCatalog | null>(null);
  const [provider, setProvider] = useState('piper');
  const [voice, setVoice] = useState('');
  const [agentVoices, setAgentVoices] = useState<AgentVoice[]>([]);
  const [voiceQuery, setVoiceQuery] = useState('');
  const [voiceBusy, setVoiceBusy] = useState(false);
  const [previewUrl, setPreviewUrl] = useState('');
  const [regeneratingBeat, setRegeneratingBeat] = useState('');
  const [rate, setRate] = useState(4);
  const [bgmPreset, setBgmPreset] = useState('documentary-drone');
  const [bgmGain, setBgmGain] = useState(-20);
  const [ducking, setDucking] = useState(true);
  const [allowRestricted, setAllowRestricted] = useState(false);
  const [allowRestrictedDialogue, setAllowRestrictedDialogue] = useState(false);
  const [manifest, setManifest] = useState<AudioManifest | null>(null);
  const [busy, setBusy] = useState(false);
  const [busyText, setBusyText] = useState('');
  const [error, setError] = useState<string | null>(null);
  const selectedProvider = catalog?.providers.find((item) => item.id === provider);
  const isAgentProvider = provider.startsWith('agent:');

  const load = useCallback(async () => {
    if (!workspace || !creativeId) return;
    try {
      const next = await callCapability<AudioCatalog>('media.workbench.audio.catalog', {workspace_root: workspace});
      setCatalog(next);
      setProvider(next.defaults?.provider || 'piper');
      setVoice(next.defaults?.voice || '');
      setRate(next.defaults?.rate ?? 4);
      setBgmPreset(next.defaults?.bgm_preset || 'documentary-drone');
      setBgmGain(next.defaults?.bgm_gain_db ?? -20);
      setDucking(next.defaults?.ducking ?? true);
      const status = await callCapability<{state: string; manifest?: AudioManifest}>('media.workbench.audio.status', {
        workspace_root: workspace,
        creative_id: creativeId,
      });
      setManifest(status.manifest ?? null);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      onError?.(message);
    }
  }, [workspace, creativeId, onError]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => () => {
    if (previewUrl) URL.revokeObjectURL(previewUrl);
  }, [previewUrl]);

  const loadAgentVoices = useCallback(async (providerId: string, query = '') => {
    if (!providerId.startsWith('agent:')) {
      setAgentVoices([]);
      return;
    }
    setVoiceBusy(true);
    try {
      const result = await callCapability<{items?: AgentVoice[]}>('media.workbench.audio.voice.list', {
        workspace_root: workspace,
        voice_provider: providerId,
        value: {query, self_only: false, page_size: 50, page_number: 1},
      });
      const items = result.items ?? [];
      setAgentVoices(items);
      setVoice((current) => current && items.some((item) => item.id === current) ? current : (items[0]?.id ?? ''));
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setAgentVoices([]);
      setError(message);
    } finally {
      setVoiceBusy(false);
    }
  }, [workspace]);

  useEffect(() => {
    if (isAgentProvider) void loadAgentVoices(provider, '');
  }, [provider, isAgentProvider, loadAgentVoices]);

  async function regenerateBeat(beatId: string) {
    if (!manifest) return;
    setRegeneratingBeat(beatId);
    setError(null);
    try {
      const result = await callCapability<{state: string; manifest?: AudioManifest; blockers?: Array<{message?: string}>}>('media.workbench.audio.clip.regenerate', {
        workspace_root: workspace,
        creative_id: creativeId,
        beat_id: beatId,
        voice_provider: provider,
        voice,
        voice_model: selectedProvider?.model || undefined,
        voice_license: effectiveVoiceLicense,
        voice_commercial_use: Boolean(isAgentProvider ? selectedAgentVoice?.licensed : selectedPiperVoice?.commercial_use),
        voice_rate: rate,
        allow_restricted_voice: allowRestricted,
      });
      if (result.blockers?.length) throw new Error(result.blockers.map((item) => item.message).filter(Boolean).join('；') || '单段重配失败');
      if (result.manifest) setManifest(result.manifest);
      onNotice?.('已重配 ' + beatId + '，字幕与混音已更新');
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      onError?.(message);
    } finally {
      setRegeneratingBeat('');
    }
  }

  async function previewVoice() {
    if (!voice || !isAgentProvider) return;
    setVoiceBusy(true);
    setError(null);
    setPreviewUrl('');
    try {
      const result = await callCapability<{state: string; cached?: boolean; clip?: {path?: string}; blockers?: Array<{message?: string}>}>('media.workbench.audio.speech', {
        workspace_root: workspace,
        voice_provider: provider,
        voice,
        voice_model: selectedProvider?.model || undefined,
        voice_license: effectiveVoiceLicense,
        voice_commercial_use: Boolean(selectedAgentVoice?.licensed),
        allow_restricted_voice: true,
        value: {text: '你好，这是一段声音试听。', format: 'wav', preview: true},
      });
      if (result.blockers?.length) throw new Error(result.blockers.map((item) => item.message).filter(Boolean).join('；') || '声音试听失败');
      const path = result.clip?.path;
      if (!path) throw new Error('声音试听没有返回音频路径');
      const file = await readPreviewFile(workspace, path);
      setPreviewUrl(URL.createObjectURL(bytesToBlob(file.bytes, file.kind || 'audio/wav')));
      onNotice?.(result.cached ? '已使用缓存试听' : '试听已生成并缓存');
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      onError?.(message);
    } finally {
      setVoiceBusy(false);
    }
  }

  const piper = catalog?.providers.find((item) => item.id === 'piper')?.runtime;
  const piperVoices = piper?.voices ?? [];
  const sapiVoices = catalog?.voices ?? [];
  const selectedPiperVoice = useMemo(() => piperVoices.find((item) => item.id === voice), [piperVoices, voice]);
  const selectedSapiVoice = useMemo(() => sapiVoices.find((item) => item.name === voice), [sapiVoices, voice]);
  const selectedAgentVoice = useMemo(() => agentVoices.find((item) => item.id === voice), [agentVoices, voice]);
  const voiceOptions = provider === 'piper'
    ? piperVoices.map((item) => ({id: item.id, label: `${item.name} · ${item.license}`, disabled: !item.available}))
    : isAgentProvider
      ? agentVoices.map((item) => ({id: item.id, label: `${item.title || item.id}${item.languages?.length ? ` · ${item.languages.join('/')}` : ''}`, disabled: false}))
      : sapiVoices.map((item) => ({id: item.name, label: `${item.name} · ${item.culture}`, disabled: false}));
  const restricted = (provider === 'piper' && selectedPiperVoice && !selectedPiperVoice.commercial_use) || (isAgentProvider && selectedAgentVoice && !selectedAgentVoice.licensed);
  const effectiveVoiceLicense = isAgentProvider ? (selectedAgentVoice?.licensed ? 'Fish Audio licensed voice' : 'Fish Audio provider terms; verify voice rights') : selectedPiperVoice?.license;

  async function installRuntime() {
    setBusy(true);
    setBusyText('正在下载并校验 Piper 运行时与声音（约 150 MB）…');
    setError(null);
    try {
      const result = await callCapability<{state: string; runtime: AudioRuntimeStatus}>('media.workbench.audio.runtime.install', {
        workspace_root: workspace,
        runtime_id: 'piper',
        dry_run: false,
      });
      onNotice?.(`Piper 运行时已就绪：${result.runtime.version}`);
      await load();
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      onError?.(message);
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  async function build() {
    setBusy(true);
    setBusyText('正在生成旁白、切分字幕、加入音乐并混音…');
    setError(null);
    try {
      const result = await callCapability<{state: string; manifest: AudioManifest; warnings?: string[]; attached_path?: string; blockers?: any[]}>('media.workbench.audio.build', {
        workspace_root: workspace,
        creative_id: creativeId,
        project_id: projectId || undefined,
        voice_provider: provider,
        voice,
        voice_model: selectedProvider?.model || undefined,
        voice_license: effectiveVoiceLicense,
        voice_commercial_use: Boolean(isAgentProvider ? selectedAgentVoice?.licensed : selectedPiperVoice?.commercial_use),
        voice_rate: rate,
        allow_restricted_voice: allowRestricted,
        bgm_preset: bgmPreset,
        bgm_gain_db: bgmGain,
        ducking,
        duration_seconds: durationSeconds,
      });
      if ((result as any).blockers?.length) {
        const message = (result as any).blockers.map((item: any) => item.message).join('；');
        setError(message);
        onError?.(message);
        return;
      }
      let cues = result.manifest.subtitles;
      let alignmentNote = '';
      try {
        await callCapability('media.workbench.audio.align', {workspace_root: workspace, creative_id: creativeId});
        const aligned = await callCapability<{subtitles?: Array<{start: number; end: number; text: string; beat_id?: string}>}>('media.workbench.audio.subtitle.from-alignment', {
          workspace_root: workspace,
          creative_id: creativeId,
          max_chars: 24,
        });
        if (aligned.subtitles?.length) {
          cues = aligned.subtitles;
          alignmentNote = '，已使用逐词对齐字幕';
        }
      } catch {
        alignmentNote = '，逐词对齐不可用，已按语音停顿切分字幕';
      }
      let attachNote = '';
      if (projectId) {
        try {
          const attached = await callCapability<{state: string; attached_path?: string}>('media.workbench.audio.attach', {
            workspace_root: workspace,
            project_id: projectId,
            creative_id: creativeId,
            audio_path: result.manifest.mix_path,
            subtitles: cues,
          });
          attachNote = attached.attached_path ? '，字幕已挂载到项目' : '';
        } catch (attachErr) {
          attachNote = '，但字幕挂载失败：' + (attachErr instanceof Error ? attachErr.message : String(attachErr));
        }
      }
      setManifest(result.manifest);
      const warningCount = result.warnings?.length ?? 0;
      onNotice?.(`配音与字幕已生成：${result.manifest.clips.length} 段旁白 / ${cues.length} 条字幕${warningCount ? ` / ${warningCount} 条提示` : ''}${alignmentNote}${attachNote}`);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      onError?.(message);
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  async function buildDialogue() {
    setBusy(true);
    setBusyText('正在按角色设定生成多角色对白、字幕、BGM 与混音…');
    setError(null);
    try {
      const result = await callCapability<{state: string; manifest: AudioManifest; warnings?: string[]; blockers?: any[]}>('media.workbench.audio.dialogue.build', {
        workspace_root: workspace,
        creative_id: creativeId,
        project_id: projectId || undefined,
        bgm_preset: bgmPreset,
        bgm_gain_db: bgmGain,
        ducking,
        duration_seconds: durationSeconds || undefined,
        allow_restricted_voice: allowRestrictedDialogue,
      });
      if (result.blockers?.length) {
        const message = result.blockers.map((item: any) => item.message).filter(Boolean).join('；');
        setError(message || '角色对白生成没有完成');
        onError?.(message || '角色对白生成没有完成');
        return;
      }
      let attachNote = '';
      if (projectId) {
        try {
          const attached = await callCapability<{state: string; attached_path?: string}>('media.workbench.audio.attach', {
            workspace_root: workspace,
            project_id: projectId,
            creative_id: creativeId,
            audio_path: result.manifest.mix_path,
            subtitles: result.manifest.subtitles || [],
          });
          attachNote = attached.attached_path ? '，字幕已挂载到项目' : '';
        } catch (attachErr) {
          attachNote = '，但字幕挂载失败：' + (attachErr instanceof Error ? attachErr.message : String(attachErr));
        }
      }
      setManifest(result.manifest);
      const warningCount = result.warnings?.length ?? 0;
      onNotice?.(`角色对白已生成：${result.manifest.clips.length} 段对白 / ${result.manifest.subtitles.length} 条字幕${warningCount ? ` / ${warningCount} 条提示` : ''}${attachNote}`);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      onError?.(message);
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }
  async function recheck() {
    if (!manifest?.mix_path) return;
    setBusy(true);
    setBusyText('正在复查响度与峰值…');
    try {
      const result = await callCapability<{qa: AudioQA}>('media.workbench.audio.qa', {
        workspace_root: workspace,
        path: manifest.mix_path,
        expected_duration_seconds: durationSeconds,
      });
      setManifest({...manifest, qa: result.qa});
      onNotice?.(`音频检查：${humanizeQualityStatus(result.qa.status)} · ${result.qa.integrated_lufs ?? '—'} LUFS · ${result.qa.true_peak_dbtp ?? '—'} dBTP`);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      onError?.(message);
    } finally {
      setBusy(false);
      setBusyText('');
    }
  }

  const qa = manifest?.qa;
  const qaTone = qa?.status === 'passed' ? 'ok' : qa?.status === 'warning' ? 'warn' : qa?.status === 'failed' ? 'bad' : undefined;

  return (
    <Panel title="配音、字幕与音乐" icon={Volume2} actions={
      <>
        <button type="button" className="btn btn-ghost" onClick={() => void load()} disabled={busy} title="刷新音频状态"><RefreshCw size={11} />刷新</button>
        {piper && !piper.installed ? <button type="button" className="btn" onClick={() => void installRuntime()} disabled={busy}><Download size={11} />安装 Piper</button> : null}
        <button type="button" className="btn btn-primary" data-testid="audio-dialogue-build" onClick={() => void buildDialogue()} disabled={busy || !catalog} title="按角色设定中的 voice_profile 生成多角色对白">
          <Mic2 size={11} />生成角色对白
        </button>
        <button type="button" className="btn btn-ghost" data-testid="audio-narration-build" onClick={() => void build()} disabled={busy || !catalog} title="使用当前全局音色生成旁白与字幕">
          <Captions size={11} />生成旁白与字幕
        </button>
      </>
    }>
      {busy ? <div className="rounded-md border px-3 py-2 text-[11px]" style={{borderColor: 'var(--accent-line)', background: 'var(--accent-soft)', color: 'var(--accent)'}}>{busyText}</div> : null}
      {error ? <div className="flex items-start gap-2 rounded-md border px-3 py-2 text-[11px]" style={{borderColor: 'rgba(255,120,120,.35)', background: 'rgba(255,120,120,.08)', color: 'var(--danger)'}}><AlertTriangle size={12} className="mt-0.5 shrink-0" /><span>{friendlyError(error, '音频处理没有完成，请重试。')}</span></div> : null}

      <div className="grid gap-2 md:grid-cols-2">
        <label className="text-[10px]" style={{color: 'var(--fg-dim)'}}>
          配音服务
          <select className="mt-1 w-full rounded-md border px-2 py-1.5 text-[11px]" style={{borderColor: 'var(--line)', background: 'var(--ink-850)', color: 'var(--fg)'}} value={provider} onChange={(event) => { const next = event.target.value; setProvider(next); setPreviewUrl(''); if (next === 'piper') setVoice(piperVoices.find((item) => item.available)?.id ?? ''); else if (next.startsWith('agent:')) setVoice(''); else setVoice(sapiVoices.find((item) => item.default)?.name ?? sapiVoices[0]?.name ?? ''); }}>
            {(catalog?.providers ?? []).map((item) => <option key={item.id} value={item.id} disabled={!item.available && item.id !== 'piper'}>{item.name}{item.available ? '' : '（未就绪）'}</option>)}
          </select>
        </label>
        <label className="text-[10px]" style={{color: 'var(--fg-dim)'}}>
          音色
          <select className="mt-1 w-full rounded-md border px-2 py-1.5 text-[11px]" style={{borderColor: 'var(--line)', background: 'var(--ink-850)', color: 'var(--fg)'}} value={voice} onChange={(event) => { setVoice(event.target.value); setPreviewUrl(''); }}>
            {voiceOptions.length === 0 ? <option value="">（没有可用声音）</option> : null}
            {voiceOptions.map((item) => <option key={item.id} value={item.id} disabled={item.disabled}>{item.label}{item.disabled ? '（不兼容）' : ''}</option>)}
          </select>
        </label>
        {isAgentProvider ? (
          <div className="md:col-span-2 flex flex-wrap items-center gap-2 rounded-md border px-2 py-2" style={{borderColor: 'var(--line)', background: 'rgba(255,255,255,.012)'}}>
            <input value={voiceQuery} onChange={(event) => setVoiceQuery(event.target.value)} placeholder="搜索音色名称" className="min-w-[180px] flex-1 rounded-md border px-2 py-1.5 text-[11px]" style={{borderColor: 'var(--line)', background: 'var(--ink-850)', color: 'var(--fg)'}} />
            <button type="button" className="btn btn-ghost" disabled={voiceBusy} onClick={() => void loadAgentVoices(provider, voiceQuery)}>{voiceBusy ? '读取中…' : '搜索'}</button>
            <button type="button" className="btn" disabled={voiceBusy || !voice} onClick={() => void previewVoice()}>试听</button>
            {previewUrl ? <audio controls autoPlay src={previewUrl} className="h-8 max-w-[260px]" /> : null}
          </div>
        ) : null}
        <label className="text-[10px]" style={{color: 'var(--fg-dim)'}}>
          语速（-10…10）
          <input type="range" min={-10} max={10} step={1} value={rate} onChange={(event) => setRate(Number(event.target.value))} className="mt-2 w-full" />
          <span className="font-mono text-[10px]">{rate > 0 ? `+${rate}` : rate}</span>
        </label>
        <label className="text-[10px]" style={{color: 'var(--fg-dim)'}}>
          背景音乐
          <select className="mt-1 w-full rounded-md border px-2 py-1.5 text-[11px]" style={{borderColor: 'var(--line)', background: 'var(--ink-850)', color: 'var(--fg)'}} value={bgmPreset} onChange={(event) => setBgmPreset(event.target.value)}>
            {(catalog?.bgm_presets ?? []).map((item) => <option key={item.id} value={item.id}>{item.name} · {item.license}</option>)}
          </select>
        </label>
        <label className="text-[10px]" style={{color: 'var(--fg-dim)'}}>
          BGM 音量（dB）
          <input type="number" min={-60} max={0} step={1} value={bgmGain} onChange={(event) => setBgmGain(Number(event.target.value))} className="mt-1 w-full rounded-md border px-2 py-1.5 font-mono text-[11px]" style={{borderColor: 'var(--line)', background: 'var(--ink-850)', color: 'var(--fg)'}} />
        </label>
        <label className="mt-5 flex items-center gap-2 text-[11px]" style={{color: 'var(--fg-muted)'}}>
          <input type="checkbox" checked={ducking} onChange={(event) => setDucking(event.target.checked)} />
          旁白出现时自动压低背景音乐
        </label>
      </div>

      <div className="space-y-1 rounded-md border px-3 py-2 text-[11px]" style={{borderColor: 'var(--line)', background: 'rgba(255,255,255,.012)', color: 'var(--fg-muted)'}}>
        <div>角色对白读取「角色设定 → voice_profile」，旁白使用上方的全局音色。角色自己的声音、模型与许可会写入对白清单。</div>
        <label className="flex items-center gap-2" style={{color: 'var(--fg-dim)'}}>
          <input type="checkbox" checked={allowRestrictedDialogue} onChange={(event) => setAllowRestrictedDialogue(event.target.checked)} />
          角色音色许可受限时允许生成（仅确认已获得使用权）
        </label>
      </div>

      {restricted ? (
        <label className="flex items-start gap-2 rounded-md border px-3 py-2 text-[11px]" style={{borderColor: 'rgba(230,189,62,.35)', background: 'rgba(230,189,62,.07)', color: 'var(--warn)'}}>
          <input type="checkbox" className="mt-0.5" checked={allowRestricted} onChange={(event) => setAllowRestricted(event.target.checked)} />
          <span>当前声音「{isAgentProvider ? (selectedAgentVoice?.title || voice) : selectedPiperVoice?.name}」的许可为「{effectiveVoiceLicense || '未确认'}」。确认已获得相应使用权后再生成，正式商用请核对 Provider 条款。</span>
        </label>
      ) : null}

      {manifest?.clips?.length ? (
        <div className="space-y-1 rounded-md border p-2" style={{borderColor: 'var(--line)'}}>
          <div className="text-[11px] font-semibold">{manifest.voice_provider === 'multi-character' ? '角色对白片段' : '旁白片段'}</div>
          {manifest.clips.map((clip) => (
            <div key={clip.beat_id} className="flex items-center gap-2 text-[10px]" style={{color: 'var(--fg-muted)'}}>
              <span className="w-20 shrink-0 font-mono">{clip.beat_id}</span>
              <span className="min-w-0 flex-1 truncate" title={clip.text}>{clip.text}</span>
              <span className="shrink-0 font-mono">{clip.effective_duration_seconds.toFixed(2)}s</span>
              <button type="button" className="btn btn-ghost" disabled={Boolean(regeneratingBeat)} onClick={() => void regenerateBeat(clip.beat_id)}>{regeneratingBeat === clip.beat_id ? '重配中…' : '重配'}</button>
            </div>
          ))}
        </div>
      ) : null}

      {manifest ? (
        <div className="space-y-2 rounded-md border p-3" style={{borderColor: 'var(--line)', background: 'rgba(255,255,255,.015)'}}>
          <div className="flex items-center gap-2 text-[11px] font-semibold"><ShieldCheck size={12} style={{color: 'var(--accent)'}} />音频信息</div>
          <DataRow label="配音服务 / 音色" value={manifest.voice_provider === 'multi-character' ? `多角色对白 · ${Object.keys(manifest.voice_profiles || {}).length} 个角色` : `${manifest.voice_provider} / ${manifest.voice}`} />
          {manifest.voice_provider === 'multi-character' ? (
            <div className="space-y-1 rounded-md border px-2 py-1.5" style={{borderColor: 'var(--line)'}}>
              {Object.entries(manifest.voice_profiles || {}).map(([characterId, profile]) => (
                <DataRow
                  key={characterId}
                  label={`${profile.name || characterId} · ${profile.voice || '未配置音色'}`}
                  value={profile.license || (profile.commercial_use ? '可商用' : '许可待确认')}
                  tone={profile.commercial_use ? 'ok' : 'warn'}
                />
              ))}
            </div>
          ) : (
            <DataRow label="声音许可" value={manifest.voice_license || '—'} tone={manifest.commercial_voice ? 'ok' : 'warn'} />
          )}
          <DataRow label="音频片段" value={`${manifest.clips.length} 段`} />
          <DataRow label="字幕" value={`${manifest.subtitles.length} 条`} />
          <DataRow label="BGM" value={manifest.bgm ? `${manifest.bgm.name} · ${manifest.bgm.license}` : '—'} />
          <DataRow label="混音" value={manifest.mix_path} />
          <DataRow label="音频时长" value={`${manifest.duration_seconds.toFixed(2)} s`} />
          {qa ? <>
            <DataRow label="检查状态" value={humanizeQualityStatus(qa.status)} tone={qaTone} />
            <DataRow label="整体响度" value={qa.integrated_lufs != null ? `${qa.integrated_lufs.toFixed(2)} LUFS` : '—'} />
            <DataRow label="真峰值" value={qa.true_peak_dbtp != null ? `${qa.true_peak_dbtp.toFixed(2)} dBTP` : '—'} />
            <DataRow label="采样峰值" value={qa.max_volume_db != null ? `${qa.max_volume_db.toFixed(2)} dB` : '—'} />
          </> : null}
          {(manifest.qa?.warnings ?? []).length ? <div className="text-[10px]" style={{color: 'var(--warn)'}}>{manifest.qa?.warnings?.join('；')}</div> : null}
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <button type="button" className="btn btn-ghost" onClick={() => void recheck()} disabled={busy}><ShieldCheck size={11} />复查音频</button>
            <span className="text-[10px]" style={{color: 'var(--fg-dim)'}}>字幕已加入项目；重新预览后再导出成片。</span>
          </div>
        </div>
      ) : (
        <div className="rounded-md border px-3 py-2 text-[11px]" style={{borderColor: 'var(--line)', color: 'var(--fg-dim)'}}>
          <Captions size={12} className="mr-1 inline" />还没有配音和背景音乐。生成后会自动切分字幕并完成混音。
        </div>
      )}
      {catalog?.warnings?.length ? <div className="text-[10px]" style={{color: 'var(--fg-dim)'}}>{catalog.warnings.join('；')}</div> : null}
    </Panel>
  );
}
