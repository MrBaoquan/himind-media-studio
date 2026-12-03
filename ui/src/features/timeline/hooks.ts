import {useCallback, useEffect, useMemo, useRef, useState} from 'react';
import {bytesToBlob, readArtifact, readPreviewFile} from '../../api/capability';
import {retryCapacity} from '../../utils/capability-retry';
import {createPreviewReadQueue} from '../../utils/preview-read-queue';
import type {Artifact} from './types';

const blobCache = new Map<string, string>();
const blobDataCache = new Map<string, Blob>();
const pendingBlobCache = new Map<string, Promise<string>>();
const MAX_BLOB_CACHE = 80;
const previewReadQueue = createPreviewReadQueue(3);
function trimBlobCache() {
  while (blobCache.size > MAX_BLOB_CACHE) {
    const first = blobCache.keys().next().value as string | undefined;
    if (!first) return;
    const url = blobCache.get(first);
    blobCache.delete(first);
    if (url) URL.revokeObjectURL(url);
  }
}

/** Persisted layout / preference state. Storage failures are non-fatal. */
export function usePersistentState<T>(key: string, initial: T): [T, (value: T | ((current: T) => T)) => void] {
  const [value, setValue] = useState<T>(() => {
    try {
      const raw = localStorage.getItem(key);
      if (!raw) return initial;
      return JSON.parse(raw) as T;
    } catch { return initial; }
  });
  const update = useCallback((next: T | ((current: T) => T)) => {
    setValue((current) => {
      const resolved = typeof next === 'function' ? (next as (current: T) => T)(current) : next;
      try { localStorage.setItem(key, JSON.stringify(resolved)); } catch {}
      return resolved;
    });
  }, [key]);
  return [value, update];
}

export function useArtifactBlob(workspace: string, artifactId?: string, enabled = true, mimeHint = '', retryKey = 0) {
  const [url, setUrl] = useState('');
  const [blob, setBlob] = useState<Blob | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (!enabled || !artifactId || !workspace) { setUrl(''); setBlob(null); setError(''); setLoading(false); return; }
    const key = workspace + ':' + artifactId;
    const cached = blobCache.get(key);
    if (cached) { setUrl(cached); setBlob(blobDataCache.get(key) ?? null); setError(''); setLoading(false); return; }
    let cancelled = false;
    setUrl(''); setBlob(null); setLoading(true); setError('');
    let promise = pendingBlobCache.get(key);
    if (!promise) {
      promise = (async () => {
        const result = await retryCapacity(() => previewReadQueue.run(() => readArtifact(workspace, artifactId)), () => !cancelled, {attempts: 4, baseDelayMs: 140});
        const mime = mimeHint || result.kind || 'video/mp4';
        const blob = bytesToBlob(result.bytes, mime);
        const objectUrl = URL.createObjectURL(blob);
        blobDataCache.set(key, blob);
        blobCache.set(key, objectUrl);
        trimBlobCache();
        return objectUrl;
      })().finally(() => pendingBlobCache.delete(key));
      pendingBlobCache.set(key, promise);
    }
    promise.then((objectUrl) => { if (!cancelled) { setUrl(objectUrl); setBlob(blobDataCache.get(key) ?? null); setLoading(false); } })
      .catch((err) => { if (!cancelled) { setBlob(null); setError(err instanceof Error ? err.message : String(err)); setLoading(false); } });
    return () => { cancelled = true; };
  }, [artifactId, enabled, mimeHint, retryKey, workspace]);
  return {url, blob, error, loading};
}

export function usePreviewBlob(workspace: string, path: string, enabled = true, mimeHint = '', retryKey = 0) {
  const [url, setUrl] = useState('');
  const [blob, setBlob] = useState<Blob | null>(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  useEffect(() => {
    if (!enabled || !path || !workspace) { setUrl(''); setBlob(null); setError(''); setLoading(false); return; }
    const key = 'preview:' + workspace + ':' + path;
    const cached = blobCache.get(key);
    if (cached) { setUrl(cached); setBlob(blobDataCache.get(key) ?? null); setError(''); setLoading(false); return; }
    let cancelled = false;
    setLoading(true); setError('');
    let promise = pendingBlobCache.get(key);
    if (!promise) {
      promise = (async () => {
        const result = await retryCapacity(() => previewReadQueue.run(() => readPreviewFile(workspace, path)), () => !cancelled, {attempts: 4, baseDelayMs: 140});
        const mime = mimeHint || result.kind || 'video/mp4';
        const blob = bytesToBlob(result.bytes, mime);
        const objectUrl = URL.createObjectURL(blob);
        blobDataCache.set(key, blob);
        blobCache.set(key, objectUrl);
        trimBlobCache();
        return objectUrl;
      })().finally(() => pendingBlobCache.delete(key));
      pendingBlobCache.set(key, promise);
    }
    promise.then((objectUrl) => { if (!cancelled) { setUrl(objectUrl); setBlob(blobDataCache.get(key) ?? null); setLoading(false); } })
      .catch((err) => { if (!cancelled) { setBlob(null); setError(err instanceof Error ? err.message : String(err)); setLoading(false); } });
    return () => { cancelled = true; };
  }, [enabled, mimeHint, path, retryKey, workspace]);
  return {url, blob, error, loading};
}

export function useMediaDuration(url: string) {
  const [duration, setDuration] = useState(0);
  useEffect(() => {
    if (!url) { setDuration(0); return; }
    const media = document.createElement('video');
    media.preload = 'metadata';
    media.src = url;
    let cancelled = false;
    const done = () => { if (!cancelled) setDuration(Number.isFinite(media.duration) ? media.duration : 0); };
    media.addEventListener('loadedmetadata', done);
    media.addEventListener('durationchange', done);
    return () => { cancelled = true; media.removeAttribute('src'); media.load(); };
  }, [url]);
  return duration;
}

/** Client-side audio peaks for the A-track. Decoding failures degrade to an empty wave. */
export function useAudioPeaks(blob: Blob | null, buckets = 160) {
  const [peaks, setPeaks] = useState<number[]>([]);
  useEffect(() => {
    if (!blob) { setPeaks([]); return; }
    let cancelled = false;
    (async () => {
      try {
        const arrayBuffer = await blob.arrayBuffer();
        const context = new AudioContext();
        const audio = await context.decodeAudioData(arrayBuffer.slice(0));
        const data = audio.getChannelData(0);
        const size = Math.max(1, buckets);
        const step = Math.max(1, Math.floor(data.length / size));
        const result: number[] = [];
        for (let index = 0; index < size; index++) {
          let peak = 0;
          const start = index * step;
          for (let cursor = start; cursor < Math.min(data.length, start + step); cursor += 1) {
            const value = Math.abs(data[cursor]);
            if (value > peak) peak = value;
          }
          result.push(peak);
        }
        await context.close();
        if (!cancelled) setPeaks(result);
      } catch { if (!cancelled) setPeaks([]); }
    })();
    return () => { cancelled = true; };
  }, [blob, buckets]);
  return peaks;
}

export function useEventCallback<T extends (...args: any[]) => void>(callback: T) {
  const ref = useRef(callback);
  useEffect(() => { ref.current = callback; }, [callback]);
  return useCallback((...args: any[]) => ref.current(...args), []) as T;
}
