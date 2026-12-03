type TakeMediaKind = 'video' | 'image' | 'audio' | 'file';

/** Present existing Take metadata without treating every historical result as video. */
export function shotTakeMedia(take: Record<string, any> | null | undefined) {
  const manifest = take?.generation_manifest ?? {};
  const path = String(take?.path || manifest.path || manifest.preview_path || '').split(/[?#]/)[0].toLowerCase();
  const declared = String(take?.kind || manifest.kind || '');
  const extension = path.match(/\.([a-z0-9]+)$/)?.[1] || '';
  const formats: Record<string, [TakeMediaKind, string]> = {
    mp4: ['video', 'video/mp4'], webm: ['video', 'video/webm'], mov: ['video', 'video/quicktime'],
    png: ['image', 'image/png'], jpg: ['image', 'image/jpeg'], jpeg: ['image', 'image/jpeg'], webp: ['image', 'image/webp'], gif: ['image', 'image/gif'],
    wav: ['audio', 'audio/wav'], mp3: ['audio', 'audio/mpeg'], m4a: ['audio', 'audio/mp4'], aac: ['audio', 'audio/aac'], ogg: ['audio', 'audio/ogg'], flac: ['audio', 'audio/flac'],
  };
  const format = formats[extension];
  const kind: TakeMediaKind = ['video', 'image', 'audio'].includes(declared)
    ? declared as TakeMediaKind : format?.[0] ?? 'file';
  const mimeType = format?.[0] === kind ? format[1]
    : kind === 'video' ? 'video/mp4' : kind === 'image' ? 'image/png' : kind === 'audio' ? 'audio/wav' : 'application/octet-stream';
  const label = kind === 'video' ? '视频' : kind === 'image' ? '图片' : kind === 'audio' ? '音频' : '素材';
  return {kind, label, mimeType};
}

export function shotTakeVersionLabel(takes: Array<Record<string, any>>) {
  const labels = new Set(takes.map(take => shotTakeMedia(take).label));
  return `${labels.size === 1 ? [...labels][0] : '素材'}版本`;
}
