import type {Artifact} from '../types';
import type {Timeline} from '../features/timeline/types';
import {isDeliveryArtifact} from './project-status.ts';

type Input = Pick<Artifact, 'artifact_id' | 'kind' | 'path'> & Partial<Artifact>;
type Media = Pick<Timeline, 'media' | 'tracks'>;
const key = (path: string) => path.trim().replaceAll('\\', '/').replace(/^\.\//, '').toLowerCase();
const filename = (path: string) => path.split(/[\\/]/).pop() || path;

export function sourceCatalog(artifacts: Input[], timeline?: Media | null, workspace = '') {
  const used = new Set(timeline?.tracks.flatMap(t => t.clips.map(c => c.media_id)));
  const known = new Map<string, Input>();
  const paths = new Set<string>();
  const hashes = new Set<string>();
  const sources: Artifact[] = [];
  const root = key(workspace).replace(/\/$/, '') + '/';
  const local = (s: string) => key(s).startsWith(root) ? key(s).slice(root.length) : key(s);
  const outputs = artifacts.filter(a => isDeliveryArtifact(a) || a.role === 'cover' || a.role === 'delivery');
  const ids = new Set(outputs.map(a => a.artifact_id));
  for (const a of artifacts) known.set(a.artifact_id, a);
  const reserve = (a: Input) => {
    if (a.path) paths.add(local(a.path));
    if (a.sha256) hashes.add(a.sha256.toLowerCase());
    ids.add(a.artifact_id);
  };
  outputs.forEach(reserve);
  function add(a: Input, ref: boolean) {
    if (ids.has(a.artifact_id) || paths.has(local(a.path)) || (a.sha256 && hashes.has(a.sha256.toLowerCase()))) return;
    if (!/^(video|image|audio)\//.test(a.kind)) return;
    // An ID conflict must never send a timeline URI to an unrelated artifact.
    if (ref && known.has(a.artifact_id) && local(known.get(a.artifact_id)!.path) !== local(a.path)) return;
    reserve(a);
    const title = a.title || filename(a.path) || a.artifact_id;
    sources.push({size: 0, sha256: '', created_at: '', ...a, role: 'source', renderer: ref && !known.has(a.artifact_id) ? 'source-timeline' : a.renderer,
      ready: Boolean(a.path) && a.ready !== false, title: ref ? title + (used.has(a.artifact_id) ? ' · 已用' : ' · 未用') : title});
  }
  const refs = [...(timeline?.media ?? [])].sort((a,b) => Number(used.has(b.id))-Number(used.has(a.id)));
  for (const m of refs) add({...known.get(m.id), artifact_id: m.id, kind: m.kind + '/' + (m.uri?.split('.').pop() || 'file'),
    path: m.uri || '', sha256: m.sha256 || known.get(m.id)?.sha256 || ''}, true);
  artifacts.forEach(a => add(a, false));
  return sources;
}

export function currentSeconds(timeline?: Pick<Timeline, 'duration_frames' | 'timebase'> | null) {
  const fps = timeline?.timebase?.num;
  return timeline && fps && timeline.duration_frames > 0 ? Math.round(timeline.duration_frames * timeline.timebase.den * 100 / fps) / 100 : undefined;
}

export function sourceSelection(input: string[] | null, available: string[]) {
  return input === null ? available : input.filter(id => available.includes(id));
}

// Only used video clips count. An unused render in the bin is not a graded input.
export function usesFinishedVideo(artifacts: Input[], timeline?: Media | null, workspace = '') {
  if (!timeline) return false;
  const used = new Set(timeline.tracks.flatMap(t => t.clips.map(c => c.media_id)));
  const root = key(workspace).replace(/\/$/, '') + '/';
  const local = (s: string) => key(s).startsWith(root) ? key(s).slice(root.length) : key(s);
  const videos = (timeline.media ?? []).filter(m => m.kind === 'video' && used.has(m.id));
  return artifacts.some(a => isDeliveryArtifact(a) && videos.some(m =>
    a.artifact_id === m.id || (!!m.uri && local(a.path) === local(m.uri)) ||
    (!!m.sha256 && a.sha256?.toLowerCase() === m.sha256.toLowerCase())));
}
