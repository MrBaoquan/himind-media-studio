export type Cube = {size: number; values: Float32Array; min: number[]; max: number[]};

export function parseCube(text: string): Cube {
  let size = 0, min = [0, 0, 0], max = [1, 1, 1];
  const rows: number[] = [];
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.split('#')[0].trim(); if (!line) continue;
    const parts = line.split(/\s+/);
    if (parts[0] === 'TITLE') continue;
    if (parts[0] === 'LUT_3D_SIZE') {size = Number(parts[1]); continue;}
    if (parts[0] === 'DOMAIN_MIN') {min = parts.slice(1).map(Number); continue;}
    if (parts[0] === 'DOMAIN_MAX') {max = parts.slice(1).map(Number); continue;}
    if (parts.length !== 3 || parts.some(value => !Number.isFinite(Number(value)))) throw new Error('不支持的 LUT 格式');
    rows.push(...parts.map(Number));
  }
  if (!Number.isInteger(size) || size < 2 || size > 65 || rows.length !== size ** 3 * 3 || min.length !== 3 || max.length !== 3 || min.some((value, index) => !Number.isFinite(value) || !Number.isFinite(max[index]) || max[index] <= value)) throw new Error('LUT 数据不完整');
  return {size, values: new Float32Array(rows), min, max};
}

/** Trilinear display preview; CUBE samples use red as the fastest axis. */
export function applyCube(pixels: Uint8ClampedArray, cube: Cube): Uint8ClampedArray {
  const result = new Uint8ClampedArray(pixels), n = cube.size;
  for (let i = 0; i < pixels.length; i += 4) {
    const point = [0, 1, 2].map(channel => Math.max(0, Math.min(1, (pixels[i + channel] / 255 - cube.min[channel]) / (cube.max[channel] - cube.min[channel]))) * (n - 1));
    const low = point.map(Math.floor), high = low.map(value => Math.min(n - 1, value + 1)), fraction = point.map((value, index) => value - low[index]);
    const rgb = [0, 0, 0];
    for (let b = 0; b < 2; b++) for (let g = 0; g < 2; g++) for (let r = 0; r < 2; r++) {
      const offset = (((b ? high : low)[2] * n + (g ? high : low)[1]) * n + (r ? high : low)[0]) * 3;
      const weight = (b ? fraction[2] : 1 - fraction[2]) * (g ? fraction[1] : 1 - fraction[1]) * (r ? fraction[0] : 1 - fraction[0]);
      for (let c = 0; c < 3; c++) rgb[c] += cube.values[offset + c] * weight;
    }
    for (let c = 0; c < 3; c++) result[i + c] = rgb[c] * 255;
  }
  return result;
}

export function captureLutReference(): {pixels: ImageData; label: string} {
  const canvas = document.createElement('canvas'); canvas.width = 192; canvas.height = 108;
  const context = canvas.getContext('2d', {willReadFrequently: true})!;
  // Proxy media carries the source picture without the current clip's LUT.
  const source = document.querySelector<HTMLVideoElement | HTMLImageElement>('.program-monitor-buffer[data-active="true"]');
  const width = source instanceof HTMLVideoElement ? source.videoWidth : source?.naturalWidth;
  const height = source instanceof HTMLVideoElement ? source.videoHeight : source?.naturalHeight;
  if (source && width && height) {
    try {
      const scale = Math.max(canvas.width / width, canvas.height / height);
      const cropWidth = canvas.width / scale, cropHeight = canvas.height / scale;
      context.drawImage(source, (width - cropWidth) / 2, (height - cropHeight) / 2, cropWidth, cropHeight, 0, 0, canvas.width, canvas.height);
      return {pixels: context.getImageData(0, 0, canvas.width, canvas.height), label: '当前画面'};
    } catch { /* Fall back to an original synthetic reference, never an unrelated photo. */ }
  }
  const sky = context.createLinearGradient(0, 0, 0, 108); sky.addColorStop(0, '#5b91bc'); sky.addColorStop(.6, '#ead8b2'); sky.addColorStop(1, '#3d6a4b');
  context.fillStyle = sky; context.fillRect(0, 0, 192, 108);
  context.fillStyle = '#efd4a2'; context.beginPath(); context.arc(145, 29, 15, 0, Math.PI * 2); context.fill();
  context.fillStyle = '#38645b'; context.beginPath(); context.moveTo(0, 80); context.lineTo(55, 43); context.lineTo(103, 86); context.lineTo(160, 60); context.lineTo(192, 82); context.lineTo(192, 108); context.lineTo(0, 108); context.fill();
  context.fillStyle = '#bb8261'; context.fillRect(20, 65, 26, 30);
  context.fillStyle = '#b6bbb7'; context.fillRect(48, 65, 26, 30);
  context.fillStyle = '#923e3e'; context.fillRect(76, 65, 26, 30);
  return {pixels: context.getImageData(0, 0, canvas.width, canvas.height), label: '标准参考画面'};
}
