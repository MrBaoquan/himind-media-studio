/** Client coordinates and CSS fixed coordinates differ below the host titlebar. */
export function pluginViewportBounds() {
  if (window.HiMindView && document.getElementById('himind-plugin-viewport')) {
    const rect = document.body.getBoundingClientRect();
    return {left: rect.left, top: rect.top, right: rect.right, bottom: rect.bottom, width: rect.width, height: rect.height};
  }
  return {left: 0, top: 0, right: window.innerWidth, bottom: window.innerHeight, width: window.innerWidth, height: window.innerHeight};
}

export function fixedOverlayPoint(clientX: number, clientY: number, width: number, height: number) {
  const bounds = pluginViewportBounds();
  return {
    left: Math.max(8, Math.min(clientX - bounds.left, bounds.width - width - 8)),
    top: Math.max(8, Math.min(clientY - bounds.top, bounds.height - height - 8)),
  };
}
