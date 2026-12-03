export type StyleSampleVideo = {path: string; url: string};

export function replaceStyleSampleVideo(
  current: StyleSampleVideo | null,
  path: string,
  createUrl: (path: string) => string,
  revokeUrl: (url: string) => void,
): StyleSampleVideo {
  if (current?.url) revokeUrl(current.url);
  return {path, url: createUrl(path)};
}

export function clearStyleSampleVideo(
  current: StyleSampleVideo | null,
  revokeUrl: (url: string) => void,
): null {
  if (current?.url) revokeUrl(current.url);
  return null;
}