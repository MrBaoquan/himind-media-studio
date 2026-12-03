import {useEffect, useRef, useState} from 'react';
import {callCapability} from '../../api/capability';
import {retryCapacity} from '../../utils/capability-retry';
import {createPreviewReadQueue} from '../../utils/preview-read-queue';
import {applyCube, parseCube, type Cube} from './lut-thumbnail';
import type {LutOption} from './lut-library';

const queue = createPreviewReadQueue(2);
const cache = new Map<string, Promise<Cube>>();
function loadCube(workspace: string, option: LutOption) {
  const key = `${workspace}:${option.id}`;
  let result = cache.get(key);
  if (!result) {
    result = queue.run(async () => {
      const data = await retryCapacity(() => callCapability<{base64: string}>('media.workbench.asset.read', {workspace_root: workspace, pack_id: option.packId, version: option.version, resource_id: option.resourceId}));
      return parseCube(atob(data.base64));
    });
    cache.set(key, result);
    result.catch(() => cache.delete(key));
    if (cache.size > 90) cache.delete(cache.keys().next().value!);
  }
  return result;
}

export function LutEffectCard({option, workspace, reference, selected, disabled, pending, onApply}: {option: LutOption; workspace: string; reference: ImageData; selected: boolean; disabled: boolean; pending: boolean; onApply: () => void}) {
  const button = useRef<HTMLButtonElement>(null), canvas = useRef<HTMLCanvasElement>(null);
  const [visible, setVisible] = useState(false), [state, setState] = useState('等待预览');
  useEffect(() => {
    const element = button.current; if (!element) return;
    const observer = new IntersectionObserver(entries => {if (entries.some(entry => entry.isIntersecting)) {setVisible(true); observer.disconnect();}}, {rootMargin: '80px'});
    observer.observe(element); return () => observer.disconnect();
  }, []);
  useEffect(() => {
    if (!visible) return;
    let active = true; setState('生成预览…');
    void loadCube(workspace, option).then(cube => {
      if (!active || !canvas.current) return;
      const pixels = applyCube(reference.data, cube);
      const image = new ImageData(reference.width, reference.height); image.data.set(pixels);
      canvas.current.getContext('2d')?.putImageData(image, 0, 0); setState('');
    }).catch(() => {if (active) setState('预览暂不可用');});
    return () => {active = false;};
  }, [visible, workspace, option, reference]);
  return <button ref={button} type="button" className="inspector-lut-option" aria-label={`${option.name} · ${option.library}`} aria-pressed={selected} disabled={disabled} onClick={onApply}>
    <span className="lut-card-picture"><canvas ref={canvas} width={reference.width} height={reference.height} role="img" aria-label={`${option.name}滤镜效果`} />{state ? <span className="lut-card-state">{state}</span> : null}{selected ? <span className="lut-card-selected">已选</span> : null}</span>
    <strong>{pending ? '正在应用…' : option.name}</strong><span className="lut-card-library">{option.library}</span>
  </button>;
}
