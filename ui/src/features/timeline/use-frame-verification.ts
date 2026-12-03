import {useEffect, useRef, useState} from 'react';
import {bytesToBlob, callCapability, readPreviewFile} from '../../api/capability';
import type {Artifact, Timeline} from './types';
import {samePreviewSource, shouldAutoPreview} from './frame-preview-policy';

type FrameResult = {state: string; path: string; frame: number; sequence_frames: number; blockers?: string[]};
type Source = {workspace: string; timeline: Timeline | null; frame: number; playing: boolean; captions: boolean};

function sameSource(left: Source, right: Source) {
  return samePreviewSource(left, right);
}

export function useFrameVerification({workspace, timeline, artifacts, frame, playing, captions, auto = false}: {workspace: string; timeline: Timeline | null; artifacts: Artifact[]; frame: number; playing: boolean; captions: boolean; auto?: boolean}) {
  const [result, setResult] = useState<(FrameResult & {source: Source; url: string}) | null>(null);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState('');
  const request = useRef(0);
  const busy = useRef(false), attempted = useRef<Source | null>(null), mounted = useRef(true);
  const source = useRef<Source>({workspace, timeline, frame, playing, captions});
  source.current = {workspace, timeline, frame, playing, captions};
  useEffect(() => {
    request.current++;
    setResult(null); setError('');
    // A running local render is allowed to finish, but can never replace a newer
    // frame or project. Keep the button busy until that request settles.
  }, [workspace, timeline, frame, playing, captions]);
  useEffect(() => {mounted.current = true; return () => {mounted.current = false; request.current++;};}, []);
  useEffect(() => () => { if (result?.url) URL.revokeObjectURL(result.url); }, [result]);

  async function verify() {
    if (!timeline || playing || busy.current) return;
    const baseline = source.current;
    attempted.current = baseline; busy.current = true;
    const token = ++request.current;
    setPending(true); setError(''); setResult(null);
    try {
      const paths: Record<string, string> = {};
      for (const media of timeline.media ?? []) if (media.uri) paths[media.id] = media.uri;
      for (const artifact of artifacts) if (artifact.path && !paths[artifact.artifact_id]) paths[artifact.artifact_id] = artifact.path;
      const value = await callCapability<FrameResult>('media.workbench.timeline.frame', {workspace_root: workspace, timeline, media_paths: paths, start_frame: Math.floor(frame), burn_subtitles: captions});
      if (token !== request.current || !sameSource(baseline, source.current)) return;
      if (value.state !== 'ready' || !value.path) throw new Error(value.blockers?.join('；') || '当前帧未生成，请检查媒体关联后重试。');
      const image = await readPreviewFile(workspace, value.path);
      if (token !== request.current || !sameSource(baseline, source.current)) return;
      setResult({...value, source: baseline, url: URL.createObjectURL(bytesToBlob(image.bytes, 'image/png'))});
    } catch (cause) {
      if (token === request.current) setError(cause instanceof Error ? cause.message : String(cause));
    } finally { busy.current = false; if (mounted.current) setPending(false); }
  }

  const verifyLatest = useRef(verify); verifyLatest.current = verify;
  useEffect(() => {
    if (!shouldAutoPreview(source.current, attempted.current, auto, pending)) return;
    const timer = window.setTimeout(() => {void verifyLatest.current();}, 500);
    return () => window.clearTimeout(timer);
  }, [workspace, timeline, frame, playing, captions, auto, pending]);

  function clear() { request.current++; attempted.current = source.current; setResult(null); setError(''); }
  function imageFailed() { clear(); setError('核对画面无法显示，请重试。'); }
  const current = result && sameSource(result.source, source.current) ? result : null;
  return {verify, clear, imageFailed, result: current, pending, url: current?.url || '', error};
}
