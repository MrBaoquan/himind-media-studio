import type {ProjectSummary} from '../types';

export type LibraryAction =
  | {kind: 'preview' | 'preview-cover'}
  | {kind: 'file' | 'cover' | 'folder'; id: string; path: string};

export function libraryArtifacts(project: ProjectSummary, full: boolean) {
  const video = project.library_media;
  const latest = video?.latest_export;
  const available = project.project_link_state !== 'missing' && video?.artifact_id && video.state !== 'empty';
  const exported = available && project.workspace_root && latest && latest.video_id === video.artifact_id && latest.video_path ? latest : undefined;
  const actions: LibraryAction[] = [];
  if (exported) {
    const id = exported.video_id;
    actions.push({kind: 'file', id, path: exported.video_path});
    if (exported.cover_path) actions.push({kind: 'cover', id, path: exported.cover_path});
    actions.push({kind: 'folder', id, path: exported.video_path});
  } else if (available) {
    actions.push({kind: 'preview'});
    if (video.cover_id) actions.push({kind: 'preview-cover'});
  }
  return {
    inline: full ? actions : actions.slice(0, 1),
    menu: full ? [] : actions.slice(1),
    exported: Boolean(exported),
    hasCover: Boolean(exported ? exported.cover_path : video?.cover_id),
  };
}

// Use the same tracks for the column headings and every row, including rows without media.
export function libraryLayout(width: number, group: number, primary: number, date: number) {
  const fullWidth = Math.max(224, Math.ceil(group));
  const compactWidth = Math.max(128, Math.ceil(primary));
  const dateWidth = Math.ceil(date);
  const tracks = (thumb: number, actions: number, time: number) =>
    `${thumb}px minmax(0, 1fr) ${actions}px ${time}px 32px`;
  const fullDate = Math.max(108, dateWidth);
  const compactDate = Math.max(96, dateWidth);
  if (width >= 68 + 200 + fullWidth + fullDate + 32 + 4 * 12)
    return {mode: 'full', columns: tracks(68, fullWidth, fullDate)} as const;
  if (width >= 60 + 176 + compactWidth + compactDate + 32 + 4 * 8)
    return {mode: 'compact', columns: tracks(60, compactWidth, compactDate)} as const;
  return {mode: 'stacked', columns: '52px minmax(0, 1fr) 32px'} as const;
}
