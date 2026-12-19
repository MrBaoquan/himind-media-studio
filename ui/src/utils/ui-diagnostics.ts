import {previewGainState} from '../features/timeline/audio-gain';
function measured(element: Element) {
  const rect = element.getBoundingClientRect(), style = getComputedStyle(element);
  const backgrounds: string[] = [], ancestorOpacities: number[] = [];
  for (let ancestor: Element | null = element; ancestor; ancestor = ancestor.parentElement) {
    const computed = getComputedStyle(ancestor);
    backgrounds.push(computed.backgroundColor);
    ancestorOpacities.push(Number(computed.opacity));
  }
  const isField = element instanceof HTMLInputElement || element instanceof HTMLTextAreaElement || element instanceof HTMLSelectElement;
  const fieldLabels = isField ? [...(element.labels || [])].map(label => label.textContent?.trim()).filter(Boolean).join(' ') : '';
  const label = element.getAttribute('aria-label') || fieldLabels || (isField ? element.getAttribute('title') || '' : element.textContent?.trim().slice(0, 80));
  return {
    tag: element.tagName, id: element.id, testid: element.getAttribute('data-testid'), class: element.getAttribute('class'), role: element.getAttribute('role'), label,
    left: rect.left, right: rect.right, top: rect.top, bottom: rect.bottom, width: rect.width, height: rect.height,
    padding: [style.paddingTop, style.paddingRight, style.paddingBottom, style.paddingLeft],
    fontSize: style.fontSize, fontFamily: style.fontFamily, fontWeight: style.fontWeight, lineHeight: style.lineHeight, color: style.color,
    background: style.backgroundColor, backgrounds, opacity: Number(style.opacity), ancestorOpacities,
    borderColor: [style.borderTopColor, style.borderRightColor, style.borderBottomColor, style.borderLeftColor],
    borderWidth: [style.borderTopWidth, style.borderRightWidth, style.borderBottomWidth, style.borderLeftWidth],
    outline: {color: style.outlineColor, width: style.outlineWidth, style: style.outlineStyle, offset: style.outlineOffset},
    disabled: element.matches(':disabled') || element.getAttribute('aria-disabled') === 'true',
    tabIndex: element instanceof HTMLElement ? element.tabIndex : null, expanded: element.getAttribute('aria-expanded'),
    checked: element.getAttribute('aria-checked'), selected: element.getAttribute('aria-selected'), pressed: element.getAttribute('aria-pressed'),
    open: element instanceof HTMLDetailsElement ? element.open : null, position: style.position,
    inViewport: rect.bottom > 0 && rect.top < innerHeight && rect.right > 0 && rect.left < innerWidth,
    overflow: [style.overflowX, style.overflowY], scrollWidth: element.scrollWidth, clientWidth: element.clientWidth,
    scrollLeft: element.scrollLeft, scrollTop: element.scrollTop, scrollHeight: element.scrollHeight, clientHeight: element.clientHeight,
  };
}

/** Explicit support shortcut only. No form values, media URLs, HTML, storage or credentials. */
export function collectUiDiagnostics() {
  const visible = (element: Element) => { const rect = element.getBoundingClientRect(); return rect.width > 0 && rect.height > 0 && getComputedStyle(element).visibility !== 'hidden'; };
  const selectors = 'header,main,section,aside,h1,h2,h3,label,button,input,select,textarea,fieldset,legend,details,summary,table,thead,tbody,tr,th,td,[role="dialog"],[role="alertdialog"],[role="tab"],[data-testid],.card,.card-body,.card-header,.panel,.panel-head,.panel-body,.local-draft-recovery,.timeline-editor,.delivery-task-surface,.delivery-workspace,.delivery-preview-pane,.delivery-control-pane,.delivery-section-tabs,.delivery-section-body,.delivery-actionbar,.delivery-status-area,.candidate-review-selector,.candidate-review-body,.candidate-review-notes,#creative-panel,.creative-context-line,.creative-navigation,.creative-phase-nav,.creative-phase-status,.external-library-head,.external-library-head strong,.external-library-toolbar,.external-library-filters,.external-library-body,.external-library-list,.external-library-detail,.external-library-preview,.external-library-empty,.external-library-detail-copy,.workbench-topbar,.workbench-stagebar,.workbench-stagebar-label,.workspace-breadcrumb,.workbench-context-label,.breadcrumb-project,.timeline-viewers,.timeline-canvas-host,.nle-monitor,.nle-monitor-stage-shell,.program-monitor-stage,.program-monitor-buffer,.field-label,.cover-dock-head,.cover-dock-grid,.cover-frame-picker,.cover-frame-picker video,.cover-frame-transport,.cover-preview-notice,.cover-preview,.shot-table-scroll,.shot-selection-target,.shot-take-player,.shot-take-transport,.shot-take-transport-row,.shot-take-time,.timeline-canvas-gutter,.timeline-canvas-ruler,.timeline-canvas-scroll,.timeline-canvas-inner,.timeline-canvas-track-head';
  const exportSelectors = '.delivery-directory-row,.delivery-file-preview video,.project-export-path,.project-export-actions,.project-library-row,.project-library-artifacts,.cover-work-area,.cover-inspector-tabs,.cover-inspector-body,.cover-dock-source,.cover-edit-preview,.cover-canvas-fit,.cover-copy-panel,.cover-title-copy,.cover-title-lines-heading,.cover-line-selector,.cover-line-alignment,.cover-line-position,.cover-line-coordinate,.cover-typography-numbers,.cover-decoration-toggles,.sound-control-scroll,.sound-cue-actions';
  const nodes = [...document.querySelectorAll(`${selectors},${exportSelectors},.editing-workspace,.editing-center,.editing-dock,.editing-splitter,.program-monitor-controls,.timeline-canvas-toolbar,.transcript-list,.transcript-item,.transcript-timing-row,[data-shot-editor-body],#shot-editor-title,[data-shot-job],[data-shot-job-title],.atelier-production-chain-head strong,.atelier-production-chain-head span,.atelier-production-step-copy,.atelier-production-step-copy strong,.atelier-production-step-copy small,.atelier-production-step-copy em`)].filter(visible).slice(0, 2500);
  const mediaClock = [...document.querySelectorAll<HTMLMediaElement>('.program-monitor-buffer, .timeline-audio-mixer audio, [data-testid="timeline-range-video"], .sound-picture video')].filter(element => element instanceof HTMLMediaElement).map(element => ({
    kind: element.tagName.toLowerCase(), clip: element.dataset.bufferClip || element.dataset.clipId || '',
    ...(element.closest('.sound-picture') ? {soundPicture: true, duration: element.duration, seeking: element.seeking} : {}),
    ...(element.dataset.testid === 'timeline-range-video' && element instanceof HTMLVideoElement ? {
      rangePreview: true, duration: element.duration, width: element.videoWidth, height: element.videoHeight,
    } : {}),
    active: element.dataset.active, audible: element.dataset.audible, preload: element.dataset.preload,
    ...(element.dataset.duckGain !== undefined ? {track: element.dataset.trackId, musicDuckGain: Number(element.dataset.duckGain)} : {}),
    audioGraph: previewGainState(element),
    currentTime: element.currentTime, playbackRate: element.playbackRate, preservesPitch: element.preservesPitch,
    targetTime: Number(element.dataset.sourceTime), expectedRate: Number(element.dataset.timelineRate),
    paused: element.paused, ended: element.ended, readyState: element.readyState, errorCode: element.error?.code || 0,
  }));
  const monitor = document.querySelector<HTMLElement>('.program-monitor');
  const playback = {sampledAt: performance.now(), frame: Number(monitor?.dataset.playheadFrame), fps: Number(monitor?.dataset.frameRate), playing: monitor?.dataset.playing === 'true', media: mediaClock};
  const frontendBundle = [...document.querySelectorAll('script[type="module"][src]')]
    .map(script => script.getAttribute('src')?.match(/^\.\/assets\/(index-[\w-]+\.js)$/)?.[1])
    .find(Boolean) ?? null;
  return {playback, frontendBundle, schema: 'himind.media.ui-diagnostics.v1' , captured_at: new Date().toISOString(), viewport: {width: innerWidth, height: innerHeight, dpr: devicePixelRatio, scale: visualViewport?.scale || 1, scrollWidth: document.documentElement.scrollWidth, clientWidth: document.documentElement.clientWidth}, theme: document.documentElement.dataset.theme || '', focused: document.activeElement ? measured(document.activeElement) : null, nodes: nodes.map(measured)};
}
