export type MediaLibrary = {id: string; name: string; root_uri: string; access_mode: string; state: string; backend_type?: string; kind?: string};

/** Share only an in-flight read; a retry always gets a fresh repository snapshot. */
export function createMediaLibraryReader(read: () => Promise<{libraries?: unknown}>) {
  let pending: Promise<MediaLibrary[]> | undefined;
  return () => {
    if (!pending) {
      pending = Promise.resolve().then(read).then((result) => {
        if (!Array.isArray(result.libraries)) throw new Error('媒体资源库列表读取不完整，请重试');
        return result.libraries.filter((item) => item && typeof item.id === 'string' && item.id).map((item) => ({
          id: item.id, name: String(item.name || item.id), root_uri: String(item.root_uri || ''),
          access_mode: String(item.access_mode || ''), state: String(item.state || ''),
          ...(item.backend_type ? {backend_type: String(item.backend_type)} : {}),
          ...(item.kind ? {kind: String(item.kind)} : {}),
        }));
      }).finally(() => { pending = undefined; });
    }
    return pending;
  };
}

export function deliveryLibraryBlocker(selectedID: string, libraries: MediaLibrary[], state: string) {
  if (!selectedID) return '';
  if (state !== 'ready') return '请重新读取媒体库，或选择“不落地”后继续';
  const selected = libraries.find((item) => item.id === selectedID);
  if (!selected) return '原目标库已不可用，请重新选择媒体库或选择“不落地”';
  if (selected.access_mode === 'read_only') return '目标媒体库为只读，请重新选择媒体库或选择“不落地”';
  if (selected.state === 'offline') return '目标媒体库离线，请恢复连接或选择其他目标';
  return '';
}
