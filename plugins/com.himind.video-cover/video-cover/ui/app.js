const el = (id) => document.getElementById(id);
const coverOutputs = [
  { width: 1080, height: 1440, format: 'png' },
  { width: 1728, height: 2304, format: 'png' }
];

const state = {
  workspaceRoot: '',
  cacheRoot: '',
  outputDir: '',
  lastExportDirectory: '',
  sourceKind: 'image',
  image: null,
  video: null,
  durationMs: 0,
  times: [],
  selectedIndex: -1,
  extractedFrame: null,
  operation: '',
  templates: [],
  catalogLoading: false,
  previewRevision: 0,
  previewTimer: 0,
  previewRunning: false
};

function selectedTemplate() {
  return state.templates.find((item) => templateKey(item) === el('cover-template').value);
}

function templateKey(item) {
  return [item.id, item.pack_id || '', item.pack_version || '', item.style_id || ''].join('|');
}

function clearPreview(message) {
  el('cover-preview').hidden = true;
  el('cover-preview').removeAttribute('src');
  el('cover-placeholder').hidden = false;
  el('preview-placeholder-text').textContent = message;
}

async function loadTemplates() {
  const previous = el('cover-template').value;
  state.catalogLoading = true;
  updateControls();

  try {
    const result = await invokeCapability('media.cover.template.list', {
      workspace_root: state.workspaceRoot
    });
    state.templates = result.templates || [];
    el('cover-template').replaceChildren();

    for (const item of state.templates) {
      const option = document.createElement('option');
      option.value = templateKey(item);
      option.textContent = [item.signature_cn, item.name, item.pack_version ? `v${item.pack_version}` : '']
        .filter(Boolean)
        .join(' · ');
      el('cover-template').appendChild(option);
    }

    if (state.templates.some((item) => templateKey(item) === previous)) {
      el('cover-template').value = previous;
    }
    el('template-status').textContent = (result.warnings || []).join('；') || '';
  } catch (error) {
    state.templates = [];
    el('cover-template').replaceChildren();
    el('template-status').textContent = '无法读取封面样式。' + describe(error);
  } finally {
    state.catalogLoading = false;
    updateTemplate();
  }
}

function updateTemplate() {
  updateControls();
  queuePreview();
}

function invokeCapability(capabilityId, input = {}) {
  const internals = window.__TAURI_INTERNALS__ || {};
  if (typeof internals.invoke !== 'function') {
    return Promise.reject(new Error('当前不在 HiMind Agent 扩展视图窗口中'));
  }
  return internals.invoke('invoke_plugin_view_capability', { capabilityId, input });
}

function invokeHostCommand(command, input = {}) {
  const internals = window.__TAURI_INTERNALS__ || {};
  if (typeof internals.invoke !== 'function') {
    return Promise.reject(new Error('当前不在 HiMind Agent 扩展视图窗口中'));
  }
  return internals.invoke(command, input);
}

function fileBase(path) {
  return String(path || '').split(/[\\/]/).pop() || '';
}

function parentPath(path) {
  const value = String(path || '');
  const index = Math.max(value.lastIndexOf('/'), value.lastIndexOf('\\'));
  return index > 0 ? value.slice(0, index) : '';
}

function joinPath(root, relative) {
  const separator = String(root || '').includes('\\') ? '\\' : '/';
  return String(root || '').replace(/[\\/]+$/, '') + separator + relative.replace(/[\\/]+/g, separator);
}

function cachePath(relative) {
  if (!state.cacheRoot) throw new Error('Agent 未提供封面缓存目录');
  return joinPath(state.cacheRoot, relative);
}

function normalizePath(path) {
  return String(path || '').replaceAll('/', '\\').replace(/\\+$/, '').toLocaleLowerCase();
}

function defaultOutputDirectory() {
  const base = (state.workspaceRoot || state.dataDir || '').replace(/[\\/]+$/, '');
  return base ? base + '\\输出\\封面' : '';
}

function outputDirectoryPreferenceKey() {
  return `media.cover.output-directory:${normalizePath(state.workspaceRoot)}`;
}

function readOutputDirectoryPreference() {
  try {
    return localStorage.getItem(outputDirectoryPreferenceKey()) || '';
  } catch {
    return '';
  }
}

function saveOutputDirectoryPreference(path) {
  try {
    if (path) localStorage.setItem(outputDirectoryPreferenceKey(), path);
    else localStorage.removeItem(outputDirectoryPreferenceKey());
  } catch {
    // The in-memory destination remains usable when storage is unavailable.
  }
}

function isMissingHostCommand(error, command) {
  return describe(error).includes(`Command ${command} not found`);
}

function relativeToWorkspace(path) {
  const root = String(state.workspaceRoot || '').replace(/[\\/]+$/, '');
  const value = String(path || '');
  if (normalizePath(value) === normalizePath(root)) return '工作区根目录';
  return normalizePath(value).startsWith(normalizePath(root) + '\\')
    ? value.slice(root.length + 1)
    : value;
}

function outputFilename(sourceName) {
  const date = new Date();
  const stamp = [
    date.getFullYear(),
    String(date.getMonth() + 1).padStart(2, '0'),
    String(date.getDate()).padStart(2, '0'),
    String(date.getHours()).padStart(2, '0'),
    String(date.getMinutes()).padStart(2, '0'),
    String(date.getSeconds()).padStart(2, '0'),
    String(date.getMilliseconds()).padStart(3, '0')
  ].join('');
  const base = fileBase(sourceName).replace(/\.[^.]+$/, '') || 'cover';
  return `${Array.from(base).slice(0, 90).join('')}-cover-${stamp}`;
}

async function restoreOutputDirectory() {
  try {
    const result = await invokeHostCommand('resolve_plugin_output_directory', {
      workspaceRoot: state.workspaceRoot,
      defaultDirectory: '输出/封面'
    });
    setOutputDirectory(String(result?.path || ''));
    return;
  } catch (error) {
    if (!isMissingHostCommand(error, 'resolve_plugin_output_directory')) throw error;
  }

  setOutputDirectory(readOutputDirectoryPreference() || defaultOutputDirectory());
  el('template-status').textContent = '当前 Agent 使用工作区默认导出位置；升级 Agent 后可管理专用导出目录。';
}

function setOutputDirectory(path) {
  state.outputDir = path;
  updateOutputDirectoryLabel();
  updateControls();
}

function updateOutputDirectoryLabel() {
  const usesDefault = normalizePath(state.outputDir) === normalizePath(defaultOutputDirectory());
  el('output-directory-label').textContent = state.outputDir
    ? relativeToWorkspace(state.outputDir)
    : '选择导出文件夹';
  el('output-directory').title = state.outputDir || '选择导出文件夹';
  el('output-directory-hint').textContent = usesDefault
    ? '工作区默认位置'
    : state.outputDir ? '用户选择的位置' : '尚未读取位置';
  el('reset-output-directory').hidden = usesDefault || !state.outputDir;
}

function formatDuration(ms) {
  const seconds = Math.max(0, Math.round(Number(ms || 0) / 1000));
  return Math.floor(seconds / 60) + ':' + String(seconds % 60).padStart(2, '0');
}

function setStatus(text, bad = false, id = 'status') {
  const node = el(id);
  if (node.textContent !== text) node.textContent = text;
  node.classList.toggle('error', Boolean(bad));
}

function setOperation(operation = '') {
  state.operation = operation;
  updateControls();
}

function currentSource() {
  if (state.sourceKind === 'image') return state.image;
  if (!state.video || state.selectedIndex < 0) return null;
  return { ...state.video, time: state.times[state.selectedIndex] };
}

function updateControls() {
  syncDraft();
  const busy = Boolean(state.operation);
  const workspaceUnavailable = !state.workspaceRoot;
  for (const id of ['pick-video', 'image-dropzone', 'replace-image', 'pick-output-directory', 'reset-output-directory']) {
    el(id).disabled = busy || workspaceUnavailable;
  }
  el('source-image-tab').disabled = busy;
  el('source-video-tab').disabled = busy;
  el('open-output-directory').disabled = busy || !state.lastExportDirectory;
  el('load-frames').disabled = busy || !state.video;
  el('frame-grid').querySelectorAll('.sheet-cell').forEach((node) => { node.disabled = busy; });
  el('refresh-templates').disabled = busy || workspaceUnavailable || state.catalogLoading;
  el('retry-preview').disabled = busy;

  const hasTitle = Boolean(el('title').value.trim());
  const canExport = !busy && !state.catalogLoading && Boolean(state.outputDir)
    && Boolean(selectedTemplate()) && Boolean(currentSource()) && hasTitle;
  el('render-cover').disabled = !canExport;
  el('render-cover').textContent = state.operation === 'export' ? '正在导出…' : '导出封面';
  el('cover-template').disabled = state.catalogLoading || !state.templates.length;
  if (!busy && !state.lastExportDirectory && !el('status').classList.contains('error')) {
    setStatus(currentSource() && !hasTitle ? '输入标题后可导出。' : '');
  }
}

function extractDuration(result) {
  return Number(result?.duration_ms || result?.video?.duration_ms || result?.media?.duration_ms || 0);
}

function describe(error) {
  return String(error?.message || error || '未知错误');
}

async function loadWorkspace() {
  try {
    const context = await window.__TAURI_INTERNALS__.invoke('get_plugin_view_context', {});
    state.dataDir = context?.data_dir || context?.data_root || '';
    state.workspaceRoot = context?.workspace_root || state.dataDir || '';
    state.cacheRoot = context?.cache_root || '';
    el('workspace-status').textContent = state.workspaceRoot ? '工作区已连接' : '没有可用工作区';
    if (state.workspaceRoot) await restoreOutputDirectory();
    await loadTemplates();
    if (!state.workspaceRoot) setStatus('连接工作区后即可导出封面。', true);
  } catch (error) {
    el('workspace-status').textContent = '工作区连接失败';
    setStatus('无法读取当前工作区。' + describe(error), true);
  }
}

async function chooseOutputDirectory() {
  if (state.operation || !state.workspaceRoot) return;
  setOperation('folder');

  try {
    let result;
    try {
      result = await invokeHostCommand('configure_plugin_storage_directory', {
        area: 'output',
        workspaceRoot: state.workspaceRoot,
        reset: false
      });
    } catch (error) {
      if (!isMissingHostCommand(error, 'configure_plugin_storage_directory')) throw error;
      result = await invokeHostCommand('pick_workspace_directory', {});
    }
    if (result?.canceled || !result?.path) return;
    const path = String(result?.path || '').trim();
    if (!path) throw new Error('没有收到所选文件夹路径');
    setOutputDirectory(path);
    saveOutputDirectoryPreference(path);
    setStatus('导出位置已记住。');
  } catch (error) {
    if (isMissingHostCommand(error, 'pick_workspace_directory')) {
      setStatus('当前 Agent 尚不支持选择导出文件夹，封面仍可导出到工作区默认目录。');
    } else {
      setStatus('无法选择文件夹。' + describe(error), true);
    }
  } finally {
    setOperation();
  }
}

async function resetOutputDirectory() {
  if (state.operation || !state.workspaceRoot) return;
  setOperation('folder');
  try {
    try {
      await invokeHostCommand('configure_plugin_storage_directory', {
        area: 'output',
        workspaceRoot: state.workspaceRoot,
        reset: true
      });
      saveOutputDirectoryPreference('');
      await restoreOutputDirectory();
    } catch (error) {
      if (!isMissingHostCommand(error, 'configure_plugin_storage_directory')) throw error;
      saveOutputDirectoryPreference('');
      setOutputDirectory(defaultOutputDirectory());
    }
    setStatus('已恢复工作区默认位置。');
  } catch (error) {
    setStatus('无法恢复默认位置。' + describe(error), true);
  } finally {
    setOperation();
  }
}

async function openOutputLocation() {
  if (state.operation || !state.lastExportDirectory) return;
  setOperation('open-folder');
  try {
    await invokeHostCommand('open_folder', { path: state.lastExportDirectory });
  } catch (error) {
    setStatus('无法打开文件夹。' + describe(error), true);
  } finally {
    setOperation();
  }
}

function renderOutputFiles(files) {
  const list = el('outputs');
  list.replaceChildren();

  for (const file of files || []) {
    const row = document.createElement('div');
    row.className = 'output-item';
    const name = document.createElement('strong');
    name.textContent = fileBase(file.path);
    const meta = document.createElement('span');
    meta.textContent = `${file.width} × ${file.height} · ${String(file.format || 'PNG').toUpperCase()}`;
    row.append(name, meta);
    list.appendChild(row);
  }

  el('recent-export').hidden = !files?.length;
  el('last-export-path').textContent = relativeToWorkspace(state.lastExportDirectory);
  el('last-export-path').title = state.lastExportDirectory;
}

async function pickVideo() {
  if (state.operation || !state.workspaceRoot) return;
  setOperation('pick-video');
  setStatus('', false, 'source-status');

  try {
    const picked = await invokeCapability('media.toolkit.files.pick', {
      workspace_root: state.workspaceRoot,
      mode: 'video',
      multiple: false
    });
    const file = picked?.files?.[0];
    if (!picked || picked.canceled || !file) return;

    const probe = await invokeCapability('media.toolkit.probe', {
      workspace_root: state.workspaceRoot,
      path: file.path
    });
    state.video = file;
    state.times = [];
    state.selectedIndex = -1;
    state.extractedFrame = null;
    state.durationMs = extractDuration(probe);
    el('source-card').hidden = false;
    el('source-name').textContent = file.name || fileBase(file.path);
    el('source-meta').textContent = state.durationMs
      ? `时长 ${formatDuration(state.durationMs)}`
      : '已选择视频';
    el('frame-grid').replaceChildren();
    el('focus-field').hidden = true;
    chooseSource('video');
  } catch (error) {
    setStatus('读取视频失败。' + describe(error), true, 'source-status');
  } finally {
    setOperation();
  }
}

function chooseSource(kind) {
  state.sourceKind = kind;
  el('source-image-tab').setAttribute('aria-pressed', String(kind === 'image'));
  el('source-video-tab').setAttribute('aria-pressed', String(kind === 'video'));
  el('image-source-pane').hidden = kind !== 'image';
  el('video-source-pane').hidden = kind !== 'video';
  setStatus('', false, 'source-status');
  updateControls();
  queuePreview(true);
}

async function importImage(paths) {
  if (state.operation || !state.workspaceRoot) return;
  setOperation('import-image');
  setStatus(paths ? '正在导入图片…' : '', false, 'source-status');

  let didImport = false;
  try {
    const imported = await invokeCapability('media.toolkit.files.pick', {
      workspace_root: state.workspaceRoot,
      mode: 'image',
      multiple: false,
      ...(paths?.length ? { paths } : {})
    });
    const file = imported?.files?.[0];
    if (!imported || imported.canceled || !file) return;
    setStatus('正在导入图片…', false, 'source-status');

    const preview = await invokeCapability('media.toolkit.preview.image', {
      workspace_root: state.workspaceRoot,
      path: file.path
    });
    if (!preview?.data_url) throw new Error('图片预览不可用');

    state.image = file;
    el('source-image-thumb').src = preview.data_url;
    el('image-source-name').textContent = file.name || fileBase(file.path);
    el('image-source-name').title = el('image-source-name').textContent;
    el('image-source-meta').textContent = file.width && file.height
      ? `${file.width} × ${file.height}`
      : '';
    el('image-source-card').hidden = false;
    el('image-dropzone').hidden = true;
    didImport = true;
    chooseSource('image');
  } catch (error) {
    setStatus('导入图片失败。' + describe(error), true, 'source-status');
  } finally {
    setOperation();
    if (!paths && didImport && document.activeElement === document.body) el('replace-image').focus();
  }
}

function droppedImagePaths(event) {
  const paths = event?.payload?.paths || event?.paths || [];
  return paths.filter((path) => /\.(png|jpe?g|webp)$/i.test(String(path)));
}

async function listenForNativeDrop() {
  const internals = window.__TAURI_INTERNALS__;
  if (!internals?.transformCallback || typeof internals.invoke !== 'function') return;

  try {
    const showDropTarget = (active) => {
      document.querySelectorAll('.source-panel, .preview-panel').forEach((panel) => {
        panel.classList.toggle('is-drag-target', active);
      });
    };
    const listen = (event, callback) => internals.invoke('plugin:event|listen', {
      event,
      target: { kind: 'Any' },
      handler: internals.transformCallback(callback)
    });
    await listen('tauri://drag-drop', (event) => {
      showDropTarget(false);
      if (state.operation || !state.workspaceRoot) return;
      const paths = droppedImagePaths(event);
      if (paths.length) importImage(paths.slice(0, 1));
      else setStatus('请选择 PNG、JPG 或 WEBP 图片。', true, 'source-status');
    });
    await listen('tauri://drag-enter', (event) => {
      showDropTarget(!state.operation && Boolean(state.workspaceRoot) && droppedImagePaths(event).length > 0);
    });
    await listen('tauri://drag-leave', () => showDropTarget(false));
  } catch (_) {
    // Image selection remains available when native drag events are unavailable.
  }
}

async function loadFrames() {
  if (!state.video || state.operation) return;
  setOperation('frames');
  setStatus('正在提取候选画面…', false, 'source-status');

  try {
    const interval = Math.max(1, Math.floor((state.durationMs || 10000) / 9));
    const result = await invokeCapability('media.toolkit.frames.contact-sheet', {
      workspace_root: state.workspaceRoot,
      path: state.video.path,
      output: cachePath(`video-cover/candidates/${Date.now()}-contact.jpg`),
      columns: 3,
      rows: 3,
      interval_ms: interval,
      tile_width: 480,
      quality: 3
    });
    if (!result?.path) throw new Error('候选画面未生成');

    const preview = await invokeCapability('media.toolkit.preview.image', {
      workspace_root: state.workspaceRoot,
      path: result.path
    });
    state.times = Array.from({ length: 9 }, (_, index) =>
      Math.min(Math.max(0, state.durationMs - 20), index * (result.interval_ms || interval))
    );
    el('frame-grid').innerHTML = `<div class="contact-sheet-wrap"><img src="${preview.data_url}" alt="九宫格候选画面">${state.times.map((time, index) => `<button class="sheet-cell" type="button" data-index="${index}" aria-pressed="false" aria-label="选择第 ${index + 1} 格，${formatDuration(time)}"></button>`).join('')}</div>`;
    el('frame-grid').querySelectorAll('.sheet-cell').forEach((node) => {
      node.addEventListener('click', () => selectFrame(Number(node.dataset.index)));
    });
    el('focus-field').hidden = false;
    selectFrame(Math.max(0, state.selectedIndex));
  } catch (error) {
    setStatus('提取候选画面失败。' + describe(error), true, 'source-status');
  } finally {
    setOperation();
  }
}

function selectFrame(index) {
  if (index < 0 || index >= state.times.length) return;
  state.selectedIndex = index;
  el('frame-grid').querySelectorAll('.sheet-cell').forEach((node, cellIndex) => {
    node.classList.toggle('selected', cellIndex === index);
    node.setAttribute('aria-pressed', String(cellIndex === index));
  });
  updateControls();
  setStatus(`已选画面 · ${formatDuration(state.times[index])}`, false, 'source-status');
  queuePreview(true);
}

function coverInput(source) {
  const template = selectedTemplate();
  return {
    workspace_root: state.workspaceRoot,
    template_id: template.id,
    pack_id: template.pack_id,
    pack_version: template.pack_version,
    pack_content_sha256: template.pack_content_sha256,
    style_id: template.style_id,
    brand_id: template.brand_id,
    template_sha256: template.template_sha256,
    engine_version: template.engine_version,
    title: el('title').value.trim(),
    detail: el('detail').value.trim(),
    focus_x: 0.5,
    focus_y: source.time === undefined ? 0.5 : Number(el('focus-y').value) / 100
  };
}

async function sourceImagePath(source) {
  if (source.time === undefined) return source.path;
  const cached = state.extractedFrame;
  if (cached?.video === source.path && cached.time === source.time) return cached.image;

  const frame = { video: source.path, time: source.time };
  frame.image = invokeCapability('media.toolkit.frames.extract', {
    workspace_root: state.workspaceRoot,
    path: source.path,
    output_dir: cachePath(`video-cover/source/${Date.now()}-${source.time}`),
    times_ms: [source.time],
    width: 2160,
    format: 'png'
  }).then((result) => {
    const file = result?.files?.[0];
    if (!file) throw new Error('无法提取选中的视频画面');
    return file.path || file;
  });
  state.extractedFrame = frame;
  try {
    return await frame.image;
  } catch (error) {
    if (state.extractedFrame === frame) state.extractedFrame = null;
    throw error;
  }
}

function draftKey() {
  const source = currentSource();
  return JSON.stringify([source?.path, source?.time, el('title').value, el('detail').value,
    el('focus-y').value, el('cover-template').value]);
}

let savedKey;
function syncDraft() {
  const changed = savedKey !== undefined && draftKey() !== savedKey;
  el('discard-edits').hidden = !changed;
  el('discard-edits').disabled = Boolean(state.operation);
  void window.HiMindView?.setDirty?.(changed || state.operation === 'export', 'cover').catch(console.error);
}

function queuePreview(sourceChanged = false) {
  syncDraft();
  const source = currentSource();
  const available = Boolean(source && selectedTemplate());
  state.previewRevision += 1;
  clearTimeout(state.previewTimer);
  state.previewTimer = 0;
  el('retry-preview').hidden = true;

  if (sourceChanged || !available || el('cover-preview').hidden) {
    const message = available ? '正在生成预览…' : source ? '选择样式后显示预览' : '选择图片或视频画面';
    clearPreview(message);
  }
  setStatus(available && !el('cover-preview').hidden ? '正在更新预览…' : '', false, 'preview-status');
  if (available) state.previewTimer = setTimeout(refreshPreview, sourceChanged ? 0 : 400);
}

async function composePreview(result) {
  if (!result?.preview_data_url) throw new Error('封面预览不可用');
  if (!result.preview_layers?.length) return result.preview_data_url;

  const urls = [result.preview_data_url, ...result.preview_layers.map((layer) => layer.data_url)];
  const [base, ...layers] = await Promise.all(urls.map(async (url) => {
    const image = new Image();
    image.src = url;
    await image.decode();
    return image;
  }));
  const canvas = document.createElement('canvas');
  canvas.width = base.naturalWidth;
  canvas.height = base.naturalHeight;
  const context = canvas.getContext('2d');
  for (const image of [base, ...layers]) context.drawImage(image, 0, 0);
  return canvas.toDataURL();
}

async function refreshPreview() {
  state.previewTimer = 0;
  const source = currentSource();
  if (state.previewRunning || !source || !selectedTemplate()) return;
  const revision = state.previewRevision;
  const input = coverInput(source);
  state.previewRunning = true;
  try {
    const path = await sourceImagePath(source);
    if (revision !== state.previewRevision) return;
    const result = await invokeCapability('media.cover.layout.render', {
      ...input,
      source_image: path,
      outputs: coverOutputs.slice(0, 1),
      preview_only: true
    });
    if (revision !== state.previewRevision) return;
    const preview = await composePreview(result);
    if (revision !== state.previewRevision) return;
    el('cover-placeholder').hidden = true;
    el('cover-preview').src = preview;
    el('cover-preview').hidden = false;
    setStatus((result.warnings || []).join('；'), false, 'preview-status');
  } catch (error) {
    if (revision !== state.previewRevision) return;
    if (el('cover-preview').hidden) clearPreview('无法显示预览');
    setStatus('预览更新失败。' + describe(error), true, 'preview-status');
    el('retry-preview').hidden = false;
  } finally {
    state.previewRunning = false;
    if (revision !== state.previewRevision && !state.previewTimer && currentSource() && selectedTemplate()) {
      state.previewTimer = setTimeout(refreshPreview, 0);
    }
  }
}

async function renderCover() {
  if (el('render-cover').disabled) return;
  const source = currentSource();
  const input = coverInput(source);
  const sourceName = source.name || fileBase(source.path);
  const exportingKey = draftKey();
  setOperation('export');
  setStatus('正在导出封面…');
  try {
    const result = await invokeCapability('media.cover.layout.render', {
      ...input,
      source_image: await sourceImagePath(source),
      output_dir: state.outputDir,
      filename: outputFilename(sourceName),
      outputs: coverOutputs
    });
    const directory = parentPath(result.files?.[0]?.path || '');
    if (!directory) throw new Error('未收到导出的文件路径');
    savedKey = exportingKey;
    state.lastExportDirectory = directory;
    renderOutputFiles(result.files);
    setStatus(`已导出 ${result.files.length} 个文件。`);
  } catch (error) {
    setStatus('导出失败。' + describe(error), true);
  } finally {
    setOperation();
  }
}

function updateCount(input, output) {
  el(output).textContent = `${el(input).value.length} / ${el(input).maxLength}`;
  updateControls();
  queuePreview();
}

el('pick-video').addEventListener('click', pickVideo);
el('source-image-tab').addEventListener('click', () => chooseSource('image'));
el('source-video-tab').addEventListener('click', () => chooseSource('video'));
el('replace-image').addEventListener('click', () => importImage());
el('image-dropzone').addEventListener('click', () => importImage());
el('pick-output-directory').addEventListener('click', chooseOutputDirectory);
el('reset-output-directory').addEventListener('click', () => { void resetOutputDirectory(); });
el('open-output-directory').addEventListener('click', openOutputLocation);
el('load-frames').addEventListener('click', loadFrames);
el('render-cover').addEventListener('click', renderCover);
el('retry-preview').addEventListener('click', () => queuePreview());
el('title').addEventListener('input', () => updateCount('title', 'title-count'));
el('detail').addEventListener('input', () => updateCount('detail', 'detail-count'));
el('focus-y').addEventListener('input', () => {
  const value = Number(el('focus-y').value);
  el('focus-value').textContent = value === 50 ? '居中' : value < 50 ? '偏上' : '偏下';
  queuePreview();
});
el('cover-template').addEventListener('change', updateTemplate);
el('refresh-templates').addEventListener('click', loadTemplates);

el('discard-edits').addEventListener('click', async () => {
  if (state.operation || !window.confirm('放弃未导出的修改并重新加载封面工具？')) return;
  await window.HiMindView?.setDirty?.(false, 'cover');
  window.location.reload();
});
window.HiMindView?.begin('正在加载封面工具…');
updateControls();
void loadWorkspace().then(() => {
  savedKey = draftKey();
  syncDraft();
  window.HiMindView?.ready();
}).catch(error => window.HiMindView?.fail(error));
listenForNativeDrop();
