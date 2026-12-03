import {useEffect, useState} from 'react';
import {callCapability} from '../api/capability';
import {UserError} from '../components/ui';
import {useMediaLibraries} from './use-media-libraries';

type Archive = {id:string;state:string;error?:string;request?:{items?:Array<{title?:string}>}};
export function MediaArchive({workspace}:{workspace:string}) {
  const {libraries} = useMediaLibraries(true);
  const [enabled,setEnabled] = useState(false), [library,setLibrary] = useState('');
  const [savedEnabled,setSavedEnabled] = useState(false);
  const [recoveryCreative,setRecoveryCreative] = useState('');
  const [items,setItems] = useState<Archive[]>([]), [error,setError] = useState(''), [message,setMessage] = useState(''), [busy,setBusy] = useState(false);
  async function refresh() {
    try {
      const result = await callCapability<any>('media.workbench.archive.status',{workspace_root:workspace});
      setEnabled(Boolean(result.policy?.enabled));setSavedEnabled(Boolean(result.policy?.enabled));setLibrary(result.policy?.library_id||'');setItems(Array.isArray(result.items)?result.items.filter((item:Archive)=>item.id):[]);setError(result.projection_error?.message||'');
      setRecoveryCreative(result.projection_error?.message?result.projection_error.creative_id||'':'');
    } catch(reason) {setError(reason instanceof Error?reason.message:String(reason));}
  }
  useEffect(()=>{if(workspace)void refresh();},[workspace]);
  async function save() {
    if(enabled&&!library){setError('请选择可写资源库。');return;}
    setBusy(true);setError('');setMessage('');
    try {await callCapability('media.workbench.archive.configure',{workspace_root:workspace,document:{enabled,library_id:library}});setMessage(enabled?'已开启，后续采用的 AI 镜头会自动归档。':'已关闭自动归档。');await refresh();}
    catch(reason){setError(reason instanceof Error?reason.message:String(reason));}finally{setBusy(false);}
  }
  async function retry(id:string) {
    setBusy(true);setError('');
    try {await callCapability('media.workbench.archive.retry',{workspace_root:workspace,job_id:id});setMessage('已提交重试，可刷新查看结果。');await refresh();}
    catch(reason){setError(reason instanceof Error?reason.message:String(reason));}finally{setBusy(false);}
  }
  async function recover() {
    setBusy(true);setError('');
    try {await callCapability('media.workbench.archive.reconcile',{workspace_root:workspace,creative_id:recoveryCreative});setMessage('已补齐归档意图，现有生成结果会继续入库。');await refresh();}
    catch(reason){setError(reason instanceof Error?reason.message:String(reason));}finally{setBusy(false);}
  }
  const names:Record<string,string>={pending:'待归档',running:'归档中',failed:'归档失败',completed:'已入库'};
  return <section className="mt-4" data-testid="media-archive">
    <div className="mb-2 flex items-center gap-2"><strong className="text-[12px]">素材归档</strong><button type="button" className="btn btn-ghost ml-auto" disabled={busy} onClick={()=>void refresh()}>刷新归档</button></div>
    <details><summary className="cursor-pointer text-[12px]">自动归档设置 · {savedEnabled?'已开启':'未开启'}</summary>
      <p className="my-2 text-[12px]" style={{color:'var(--fg-muted)'}}>开启后，采用的 AI 镜头会保存到媒体库。交付成片沿用导出页选择的资源库。</p>
      <div className="flex flex-wrap items-center gap-2"><label className="flex items-center gap-1 text-[12px]"><input type="checkbox" checked={enabled} disabled={busy} onChange={event=>setEnabled(event.target.checked)} />自动归档采用的 AI 镜头</label>
        <select className="field" aria-label="自动归档目标库" disabled={busy} value={library} onChange={event=>setLibrary(event.target.value)}><option value="">选择可写资源库</option>{libraries.filter(item=>item.access_mode!=='read_only').map(item=><option key={item.id} value={item.id}>{item.name}</option>)}</select>
        <button type="button" className="btn" disabled={busy} onClick={()=>void save()}>保存归档设置</button></div>
    </details>
    {error?<UserError error={error} context="素材归档" compact />:null}
    {recoveryCreative?<button type="button" className="btn mt-2" disabled={busy} onClick={()=>void recover()}>补齐归档任务</button>:null}
    {message?<p className="mt-2 text-[12px]" role="status">{message}</p>:null}
    {!items.length?<p className="mt-2 text-[12px]" style={{color:'var(--fg-dim)'}}>还没有素材归档任务。</p>:items.map(item=><div key={item.id} className="mt-2 rounded-lg border p-3" style={{borderColor:'var(--line)'}}><div className="flex items-center gap-2"><span className="min-w-0 flex-1 truncate text-[12px]">{item.request?.items?.[0]?.title||'素材归档'}</span><span className="badge">{names[item.state]||'待处理'}</span>{['failed','pending'].includes(item.state)?<button type="button" className="btn" disabled={busy} onClick={()=>void retry(item.id)}>重试归档</button>:null}</div>{item.error?<p className="mt-1 text-[12px]" style={{color:'var(--err)'}}>{item.error}</p>:null}</div>)}
  </section>;
}
