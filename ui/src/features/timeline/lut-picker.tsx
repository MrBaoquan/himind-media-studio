import {useEffect, useRef, useState} from 'react';
import {callCapability} from '../../api/capability';
import type {AssetPack} from '../../types';
import {lutOptions, lutTarget, type LutOption} from './lut-library';
import {LutEffectCard} from './lut-effect-card';
import {captureLutReference} from './lut-thumbnail';
import {retryCapacity} from '../../utils/capability-retry';

export function LutPicker({workspace, value, disabled, onChange}: {workspace: string; value: string; disabled: boolean; onChange: (path: string) => void}) {
  const [options, setOptions] = useState<LutOption[]>([]), [query, setQuery] = useState(''), [library, setLibrary] = useState('');
  const [loading, setLoading] = useState(true), [error, setError] = useState(''), [pending, setPending] = useState(''), [reload, setReload] = useState(0);
  const [reference, setReference] = useState(captureLutReference);
  const generation = useRef(0), current = useRef({workspace, onChange, disabled}); current.current = {workspace, onChange, disabled};
  useEffect(() => {
    const token = ++generation.current;
    setLoading(true); setError(''); setOptions([]); setLibrary(''); setPending('');
    void retryCapacity(() => callCapability<{items: AssetPack[]}>('media.workbench.asset.list', {workspace_root: workspace}), () => token === generation.current, {attempts: 5}).then(result => {
      if (token === generation.current) setOptions(lutOptions(result.items ?? []));
    }).catch(() => {if (token === generation.current) setError('滤镜库读取失败，请重试。');}).finally(() => {if (token === generation.current) setLoading(false);});
    return () => {generation.current++;};
  }, [workspace, reload]);
  const selected = options.find(option => value.replaceAll('\\', '/').includes(`/${option.packId}/${option.version}/`) && value.replaceAll('\\', '/').endsWith(`/${option.resourceId}.cube`));
  const matches = options.filter(option => (!library || option.packId === library) && `${option.name} ${option.library}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  async function apply(option: LutOption) {
    const token = generation.current, sourceWorkspace = workspace;
    setPending(option.id); setError('');
    try {
      const target = lutTarget(option);
      const result = await callCapability<{target?: string; state?: string}>('media.workbench.asset.materialize', {workspace_root: workspace, pack_id: option.packId, version: option.version, resource_id: option.resourceId, target_dir: target});
      if (token !== generation.current || sourceWorkspace !== current.current.workspace || current.current.disabled) return;
      if (!result.target || result.state === 'blocked') throw new Error('blocked');
      current.current.onChange(target);
    } catch {if (token === generation.current) setError('滤镜无法应用。请检查素材包文件与使用权限，或选择其他滤镜。');}
    finally {if (token === generation.current) setPending('');}
  }
  return <section className="inspector-lut-library" aria-label="滤镜库">
    <div className="inspector-section-heading"><h3>滤镜</h3><button type="button" className="btn btn-ghost" disabled={disabled || !value || Boolean(pending)} onClick={() => onChange('')}>移除滤镜</button></div>
    <p className="inspector-lut-current" role="status">{value ? `当前：${selected?.name || value.split(/[\\/]/).at(-1)?.replace(/\.cube$/i, '')}` : '当前：无滤镜'}</p>
    <input className="field" type="search" value={query} onChange={event => setQuery(event.target.value)} aria-label="搜索滤镜" placeholder="搜索人像、胶片或名称" />
    <select className="field" aria-label="滤镜资源库" value={library} onChange={event => setLibrary(event.target.value)}><option value="">全部资源库</option>{Array.from(new Map(options.map(option => [option.packId, option.library]))).map(([id, name]) => <option key={id} value={id}>{name}</option>)}</select>
    {loading ? <p role="status">正在读取滤镜…</p> : null}
    {error ? <div className="inspector-lut-error" role="alert">{error}<button type="button" className="btn" disabled={Boolean(pending)} onClick={() => setReload(value => value + 1)}>重新读取</button></div> : null}
    {!loading && !error && !options.length ? <p>还没有可用滤镜。安装含 LUT 的素材包后重新读取。</p> : null}
    {!loading && !error && options.length > 0 && !matches.length ? <p role="status">没有匹配的滤镜。<button type="button" className="btn btn-ghost" onClick={() => {setQuery(''); setLibrary('');}}>清除筛选</button></p> : null}
    <div className="lut-reference-toolbar"><span>{reference.label} · 仅滤镜效果</span><button type="button" className="btn btn-ghost" onClick={() => setReference(captureLutReference())}>更新参考画面</button></div>
    <div className="inspector-lut-list" aria-label="可用滤镜">{matches.map(option => <LutEffectCard key={option.id} option={option} workspace={workspace} reference={reference.pixels} selected={selected?.id === option.id} disabled={disabled || Boolean(pending)} pending={pending === option.id} onApply={() => void apply(option)} />)}</div>
    {selected ? <small>{selected.license}{selected.license.includes('BY') ? ' · 使用时须保留作者署名' : ''}</small> : null}
    <details className="inspector-advanced"><summary>自定义 LUT 路径</summary><label className="inspector-field"><span>工作区内的 .cube 文件</span><input key={value} className="field" aria-label="LUT 路径" defaultValue={value} disabled={disabled || Boolean(pending)} onBlur={event => {const next = event.currentTarget.value.trim(); if (next !== value) onChange(next);}} onKeyDown={event => {if (event.key === 'Escape') {event.preventDefault(); event.stopPropagation(); event.currentTarget.value = value; event.currentTarget.blur();} else if (event.key === 'Enter') {event.preventDefault(); event.stopPropagation(); event.currentTarget.blur();}}} /></label></details>
  </section>;
}
