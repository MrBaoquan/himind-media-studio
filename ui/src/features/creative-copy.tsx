import {useEffect, useState} from 'react';
import {callCapability} from '../api/capability';
import type {CreativePackage} from '../types';

export function CreativeCopyEditor({workspace, creative, onSaved, onDirtyChange}: {workspace: string; creative: CreativePackage; onSaved: (next: CreativePackage) => void; onDirtyChange?: (dirty: boolean) => void}) {
  const [main, setMain] = useState(creative.copy?.screen?.main || '');
  const [sub, setSub] = useState(creative.copy?.screen?.sub || '');
  const initialCoverMain = creative.copy?.cover?.main ?? creative.copy?.screen?.main ?? '';
  const initialCoverSub = creative.copy?.cover?.sub ?? creative.copy?.screen?.sub ?? '';
  const [coverMain, setCoverMain] = useState(initialCoverMain);
  const [coverSub, setCoverSub] = useState(initialCoverSub);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const dirty = main !== (creative.copy?.screen?.main || '') || sub !== (creative.copy?.screen?.sub || '') || coverMain !== initialCoverMain || coverSub !== initialCoverSub;
  const validCover = Boolean(coverMain.trim()) && [...coverMain.trim()].length <= 30 && [...coverSub.trim()].length <= 40;
  useEffect(() => onDirtyChange?.(dirty), [dirty, onDirtyChange]);
  async function save() {
    setBusy(true); setError('');
    try {
      const value = {...creative.copy, schema: 'himind.media.content-copy.v1', screen: {...creative.copy?.screen, main, sub}, cover: {...creative.copy?.cover, main: coverMain, sub: coverSub, derived_from: 'screen'}};
      const result = await callCapability<{creative: CreativePackage}>('media.workbench.creative.update', {workspace_root: workspace, creative_id: creative.id, expected_updated_at: creative.updated_at, section: 'copy', value});
      onSaved(result.creative);
    } catch (reason) {setError(String(reason));} finally {setBusy(false);}
  }
  return <section className="card space-y-3 p-4" aria-label="正式文字">
    <h2 className="font-semibold">主副标题</h2>
    <p className="text-sm">已采用的文字保存在创作稿中。视频文字与封面文字可分别调整。</p>
    <label className="block">主标题<input className="input w-full" aria-label="屏幕主标题" value={main} maxLength={60} onChange={e => setMain(e.target.value)} /></label>
    <label className="block">副标题<textarea className="input w-full" aria-label="屏幕副标题" value={sub} maxLength={120} onChange={e => setSub(e.target.value)} /></label>
    <label className="block">封面主标题<input className="input w-full" aria-label="封面主标题" value={coverMain} maxLength={30} onChange={e => setCoverMain(e.target.value)} /></label>
    <label className="block">封面副标题<textarea className="input w-full" aria-label="封面副标题" value={coverSub} maxLength={40} onChange={e => setCoverSub(e.target.value)} /></label>
    {!validCover ? <p role="alert">封面主标题需为 1–30 字，副标题最多 40 字。</p> : null}
    <button type="button" className="btn" disabled={busy || !main.trim() || !validCover} onClick={() => void save()}>{busy ? '正在保存' : '保存文字'}</button>
    {dirty ? <p role="status">文字尚未保存，保存后可生成短片。</p> : null}
    {error ? <p role="alert">{error}</p> : null}
  </section>;
}

export function MontageWorkspace({workspace, creative, onBack, onSaved, onOpen}: {workspace: string; creative: CreativePackage; onBack: () => void; onSaved: (next: CreativePackage) => void; onOpen: (id: string) => void}) {
  const [video, setVideo] = useState('');
  const [music, setMusic] = useState('');
  const [videoStart, setVideoStart] = useState('0');
  const [musicStart, setMusicStart] = useState('0');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [copyDirty, setCopyDirty] = useState(false);
  async function prepare() {
    setBusy(true); setError('');
    try {
      const result = await callCapability<{state: string; project_id?: string; blockers?: string[]}>('media.workbench.creative.montage.prepare', {workspace_root: workspace, creative_id: creative.id, expected_updated_at: creative.updated_at, value: {video_path: video, music_path: music, video_start_seconds: Number(videoStart), music_start_seconds: Number(musicStart)}});
      if (result.state !== 'ready' || !result.project_id) throw new Error(result.blockers?.join('；') || '短片尚未准备完成，请检查素材与文字。');
      onOpen(result.project_id);
    } catch (reason) {setError(String(reason));} finally {setBusy(false);}
  }
  return <main className="h-full overflow-auto p-6 space-y-4" aria-label="音乐短片创作">
    <button className="btn" onClick={onBack}>返回创作列表</button>
    <h1 className="text-xl font-semibold">{creative.title}</h1>
    <p>{creative.brief.duration_seconds} 秒音乐短片 · {creative.brief.goal}</p>
    <CreativeCopyEditor key={`${creative.id}:${creative.revision}`} workspace={workspace} creative={creative} onSaved={onSaved} onDirtyChange={setCopyDirty} />
    <section className="card space-y-3 p-4" aria-label="画面与BGM">
      <h2 className="font-semibold">画面与 BGM</h2>
      <p>选择工作区内的视频和音频。生成后在时间线预览、调整并导出，再进入封面。</p>
      <label className="block">视频路径<input className="input w-full" aria-label="视频路径" placeholder="工作区内的相对路径" value={video} onChange={e => setVideo(e.target.value)} /></label>
      <label className="block">视频起点（秒）<input className="input" aria-label="视频起点" type="number" min="0" step="0.1" value={videoStart} onChange={e => setVideoStart(e.target.value)} /></label>
      <label className="block">BGM 路径<input className="input w-full" aria-label="BGM路径" placeholder="工作区内的音频路径" value={music} onChange={e => setMusic(e.target.value)} /></label>
      <label className="block">BGM 起点（秒）<input className="input" aria-label="BGM起点" type="number" min="0" step="0.1" value={musicStart} onChange={e => setMusicStart(e.target.value)} /></label>
      <button className="btn btn-primary" disabled={busy || copyDirty || !video.trim() || !music.trim()} onClick={() => void prepare()}>{busy ? '正在准备时间线' : '生成短片时间线'}</button>
      {error ? <p role="alert">{error}</p> : null}
    </section>
  </main>;
}
