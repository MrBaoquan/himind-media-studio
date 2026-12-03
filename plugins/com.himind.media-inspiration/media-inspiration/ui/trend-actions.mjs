// Application actions consume the host's authorized media-library capabilities.
// Media jobs retain their own idempotency, cancellation and persistent receipts.
const libraryRoutes = {
  'media-library.remote.preview': 'media.inspiration.video.preview',
  'media-library.remote.preview.cancel': 'media.inspiration.video.preview.cancel',
  'media-library.remote.resolve': 'media.inspiration.video.resolve',
  'media-library.discovery.search': 'media.inspiration.video.search',
  'media-library.acquisition.start': 'media.inspiration.video.acquire',
  'media-library.acquisition.status': 'media.inspiration.video.acquisition.status',
};
export async function invokeTrendCapability(host, workspace_root, id, input) {
  const route = libraryRoutes[id];
  try {
    return await host('invoke_plugin_view_capability', {capabilityId: route || id, input: route ? {workspace_root, media_input: input} : input});
  } catch (error) {
    if (error?.name === 'AbortError') throw error;
    const messages = {
      'media-library.discovery.search': '暂未取得搜索结果。请在媒体库检查抖音连接、网络或官网验证后重试。原有记录已保留。',
      'media-library.remote.preview': '暂时无法播放，请重试或打开原作品。',
      'media-library.remote.preview.cancel': '暂时无法确认预览已取消，请重试。',
      'media-library.remote.resolve': '暂时无法解析这条视频，请检查原作品是否仍可访问。',
      'media-library.acquisition.start': '采集未能提交，请检查目标媒体库和抖音连接后重试。',
      'media-library.acquisition.status': '暂时无法同步入库状态，请稍后重试。',
    };
    throw new Error(messages[id] || '未能保存本次结果，请稍后重试。原有记录已保留。', {cause: error});
  }
}
export async function performTrendAction(invoke, scope, operation, input) {
  const local = {...scope, id: input.id, mode: input.mode};
  if (operation === 'video-search') {
    const receipt = await invoke('media-library.discovery.search', {provider: 'douyin', query: input.query, request_id: input.request_id});
    return invoke('media.inspiration.trend.capture', {...scope, kind: 'video', query: input.query, receipt});
  }
  if (operation === 'video-status') {
    const receipt = await invoke('media-library.acquisition.status', {job_id: input.job_id});
    return invoke('media.inspiration.trend.video.receipt', {...local, receipt});
  }
  if (operation !== 'video-import') throw new Error('不支持的热点操作。');
  if (!['audio', 'video'].includes(input.mode)) throw new Error('采集类型无效。');
  await invoke('media-library.remote.resolve', {url: input.url, playlist: false, max_items: 1});
  const audio = input.mode === 'audio';
  const receipt = await invoke('media-library.acquisition.start', {
    workspace_root: scope.workspace_root, url: input.url, title: input.title,
    library_id: input.library_id, idempotency_key: input.idempotency_key,
    mode: 'import', audio_only: audio, playlist: false, max_items: 1,
    overwrite: false, max_bytes: audio ? 134217728 : 536870912,
    ...(audio ? {purpose: 'bgm'} : {quality: 'best'}),
  });
  return invoke('media.inspiration.trend.video.receipt', {...local, receipt});
}

export async function prepareVideoPreview(invoke, url, request_id, signal) {
  const aborted = () => new DOMException('预览已取消', 'AbortError');
  if (signal.aborted) throw aborted();
  let cancellation;
  const cancel = () => { cancellation ??= invoke('media-library.remote.preview.cancel', {request_id}).catch(() => {}); };
  signal.addEventListener('abort', cancel, {once: true});
  let completed = false;
  try {
    const output = await invoke('media-library.remote.preview', {url, request_id});
    if (signal.aborted) throw aborted();
    const stream = new URL(output?.stream_url || '');
    if (stream.protocol !== 'http:' || stream.hostname !== '127.0.0.1' || stream.pathname !== '/plugin-media' || !stream.searchParams.has('ticket')) {
      throw new Error('媒体库未返回有效的本机播放地址。');
    }
    completed = true;
    return {url: stream.href, expires: Date.now() + 25 * 60 * 1000};
  } finally {
    signal.removeEventListener('abort', cancel);
    if (!completed) { cancel(); await cancellation; }
  }
}
