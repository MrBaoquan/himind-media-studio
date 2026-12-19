import {callCapability} from '../api/capability';
import type {DeliveryPublication, ExportedFiles} from '../types';

export function latestExportedFiles(videos: {artifact_id: string; publications?: DeliveryPublication[]}[]): ExportedFiles | undefined {
  let latest: ExportedFiles | undefined;
  let time = '';
  for (const video of videos) {
    for (const entry of video.publications ?? []) {
      if (entry.state !== 'published' || !entry.published_path || (entry.published_at ?? '') < time) continue;
      time = entry.published_at ?? '';
      latest = {video_id: video.artifact_id, video_path: entry.published_path, cover_path: entry.cover_outputs?.[0]?.path};
    }
  }
  return latest;
}

export async function openDeliveryArtifact(workspace: string, id: string, path?: string, mode: 'file' | 'folder' = 'file') {
  const response = await callCapability<{opened?: boolean}>('media.workbench.artifact.open', {
    workspace_root: workspace, artifact_id: id, mode, published_path: path,
  });
  if (!response.opened) throw new Error(mode === 'folder' ? '系统未能打开导出文件夹。' : '系统未能打开文件。');
}
