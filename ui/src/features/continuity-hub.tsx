import {useEffect,useState,useRef} from 'react';
import {createPortal} from 'react-dom';
import {Layers, X} from 'lucide-react';
import type {ProjectSummary,Artifact,Job} from '../types';
import {callCapability} from '../api/capability';
import {ArtifactVideo} from './artifact-video';
import {qaStatusView} from '../utils/project-status';
import './continuity-hub.css';

type Point={key:string;label:string;seconds:number;source?:string;scope?:string;clip?:string;sample?:string;changed?:boolean};
type Cue={id:string;text:string;voice:string;mood:string;at:number;pause:number;gain:number;duck:number;file:string};
type Check=Job & {artifact_id:string;adapter:string;quality_status?:string;quality_report?:Artifact['quality_report']};
type RecordState={reviews?:Record<string,{note:string;at:string}>;version:number;parent?:string;note:string;confirmations:Point[]|null;cues:Cue[]|null;
  deliveries:Array<{label:string;files:Record<string,string>;inspection:string;created:string}>|null};
type Snapshot={references?:Record<string,Artifact>;review_keys?:Record<string,string>;continuity:RecordState;artifacts:Artifact[];jobs:Check[];tracks?:Array<{name:string;clips:{id:string;text?:string}[]}>};
type Props={project:ProjectSummary|null;workspace:string;refresh:()=>void};
const blankCue:Cue={id:'',text:'',voice:'',mood:'',at:0,pause:0,gain:0,duck:-9,file:''};
const blankPoint:Point={key:'',label:'',seconds:0};
function describeFailure(reason:unknown){
 const message=String(reason);
 if(/artifact file is missing|file not found|no such file/i.test(message))return '找不到文件，请核对工作区内的路径和扩展名。';
 if(/stay inside workspace|outside workspace/i.test(message))return '请选择当前工作区内的文件。';
 const match=message.match(/"message"\s*:\s*("(?:[^"\\]|\\.)*")/);
 if(match)try{return String(JSON.parse(match[1]))}catch{/* retain plain message */}
 return message;
}
const newKey=()=> 'item-'+crypto.randomUUID();
const options=['续作记录','确认与对照','声音导演','成片检查','交付归档'];
const finished=(j:Job)=>['completed','failed','cancelled'].includes(j.status);
const checks=(s:Snapshot)=>s.jobs?.filter(j=>j.adapter==='artifact-inspection')||[];

export function ContinuityHub({project,workspace,refresh}:Props){
 const [open,setOpen]=useState(false);
 useEffect(()=>{const show=()=>setOpen(true);window.addEventListener('studio-checks',show);return()=>window.removeEventListener('studio-checks',show)},[]);
 const dialog=useRef<HTMLDialogElement>(null);
 useEffect(()=>{if(open)dialog.current?.showModal()},[open]);
 return <>
  <button type="button" className="btn btn-ghost" aria-label="续作与交付" title="续作与交付" onClick={()=>setOpen(true)}><Layers size={14}/><span className="hidden xl:inline">续作</span></button>
  {open&&createPortal(<dialog className="continuity" ref={dialog} onClose={()=>setOpen(false)} aria-label="续作与交付">
   <header><div><strong>续作与交付</strong><small>{project?.name||'未选择项目'}</small></div>
    <button className="btn" aria-label="关闭续作与交付" onClick={()=>dialog.current?.close()}><X size={16}/></button></header>
   {project&&workspace?<Panel project={project} workspace={workspace} refresh={refresh}/>:<p role="status">请先从项目库打开一个项目，再查看确认记录与交付版本。</p>}
  </dialog>,document.body)}
 </>
}

function Panel({project,workspace,refresh}:Props&{project:ProjectSummary}){
 const scope={workspace_root:workspace,project_id:project.id};
 const [data,set]=useState<Snapshot>(), [tab,select]=useState(0),[busy,block]=useState(false);
 const [notice,say]=useState(''),[error,fail]=useState(''),[note,write]=useState(''),[name,rename]=useState('');
 const [point,mark]=useState<Point>(blankPoint),[cue,voice]=useState<Cue>(blankCue);
 const [files,archive]=useState<Record<string,string>>({}),[edition,title]=useState('');
 const [base,choose]=useState(''),[replacement,other]=useState(''),[end,until]=useState(0),[retry,bump]=useState(0);
 const [reason,explain]=useState('');
 const [mode,inspect]=useState('deep'),[task,track]=useState<Check>();
 const left=useRef<HTMLVideoElement>(null),right=useRef<HTMLVideoElement>(null);
 const videos=(data?.artifacts||[]).filter(a=>a.ready&&a.role!=='source'&&a.kind.startsWith('video/'));
 const refs=Object.values(data?.references||{}).filter(a=>!videos.some(v=>v.artifact_id===a.artifact_id));
 const choices=[...videos,...refs];
 const film=videos.find(v=>v.artifact_id===base)||videos[0],alt=choices.find(v=>v.artifact_id===replacement);
 const key=film&&data?.review_keys?.[film.artifact_id];
 const reviewed=key&&data?.continuity.reviews?.[key];
 const selectedTask=task&&task.artifact_id===film?.artifact_id?task:undefined;
 const report=selectedTask?.quality_report||film?.quality_report;
 useEffect(()=>explain(''),[key]);
 const record=data?.continuity;
 const assignments=record?.confirmations||[];
 const waiting=assignments.filter(p=>p.changed).length;
 const load=async(initial=false)=>{
   const result=await callCapability<Snapshot>('media.workbench.project.context',scope);
   if(!result?.continuity)throw Error('扩展尚未返回续作档案，请刷新已激活的创作台。');
   set(result);
   if(initial){write(result.continuity.note);const active=checks(result).find(j=>!finished(j));track(active||checks(result)[0]);if(active){choose(active.artifact_id);select(3)}}
 };
 useEffect(()=>{void load(true).catch(e=>fail(String(e)))},[]);
 useEffect(()=>{
  const id=task?.job_id;
  if(!id||!task||finished(task))return;
  let closed=false;
  const t=setTimeout(()=>void callCapability<{job:Check}>('media.workbench.render.status',{workspace_root:workspace,job_id:id})
   .then(async r=>{if(closed)return;track(r.job);if(finished(r.job)){await load();refresh()}})
   .catch(e=>{if(!closed)fail(String(e))}),1600);
  return ()=>{closed=true;clearTimeout(t)};
 },[task]);
 const run=async(fn:()=>Promise<string>)=>{
  if(busy)return;block(true);fail('');say('');
  try{say(await fn())}catch(e){fail(describeFailure(e))}finally{block(false)}
 };
 function save(action:string,fields:object,message:string){
  void run(async()=>{
    const result=await callCapability<{artifact?:Artifact}>('media.workbench.project.continuity',{...scope,studio:{action,version:record?.version,...fields}});
    if(result.artifact){choose(result.artifact.artifact_id);refresh()}
    if(action==='cue')voice(blankCue);
    if(action==='confirm')mark(blankPoint);
    if(action==='review')explain('');
    await load();return message;
  });
 }
 const movie=(which:string,pick:(s:string)=>void,label:string)=><label>{label}<select value={which} onChange={e=>pick(e.target.value)}>
  <option value="">请选择成片</option>{(label==='对照样片'?choices:videos).map(v=><option key={v.artifact_id} value={v.artifact_id}>{v.title||v.artifact_id} · {new Date(v.created_at).toLocaleString()}</option>)}</select></label>;
 const main=()=>movie(film?.artifact_id||'',id=>{choose(id);if(data&&(!task||finished(task)))track(checks(data).find(j=>j.artifact_id===id))},'当前成片');
 const number=(label:string,value:number,change:(s:number)=>void,min=0,max=86400)=><label>{label}<input type="number" min={min} max={max} step="0.01" value={value} onChange={e=>change(Number(e.target.value))}/></label>;
 const startCheck=()=>void run(async()=>{
  const res=await callCapability<{job:Check;reused?:boolean}>('media.workbench.quality.artifact.record',{...scope,artifact_id:film.artifact_id,sha256:film.sha256,inspection:mode,background:true});
  track(res.job);return res.reused?'原件已有检查任务，已恢复查看。':'检查在后台运行，可关闭面板。';
 });
 return <>
  <nav>{options.map((v,i)=><button key={v} aria-pressed={i===tab} onClick={()=>{select(i);say('')}}>{v}{i===1&&waiting>0?' · '+waiting:''}</button>)}</nav>
  <div key={tab} className="continuity-body">
  {error&&<div role="alert">{error}<button className="btn" onClick={()=>void run(async()=>{await load(true);return '已刷新'})}>重新读取</button></div>}
  {!record&&!error&&<p role="status">读取项目档案…</p>}
  {record&&<fieldset disabled={busy}>
  {tab===0&&<>
   <h3>第 {project.revision} 版 · {waiting?waiting+' 项变动待核对':'已确认 '+assignments.length+' 项'}</h3>
   <p>{project.source_dir||project.name}{record.parent?'　源自 '+record.parent:''}</p>
   <label>下一步与制作决定<textarea rows={3} value={note} placeholder="写下已选方案、待改片段和下次从哪里继续" onChange={e=>write(e.target.value)}/></label>
   <button className="btn btn-primary" onClick={()=>save('note',{note},'已保存进度')}>保存进度</button>
   <h3>最近任务</h3>
   {!data?.jobs?.length&&<p>暂无渲染任务</p>}
   {data?.jobs.slice(0,4).map(j=><article key={j.job_id}><div>{j.message||j.status}<small>{j.job_id} · {j.progress}%</small></div>
    {j.artifact_id&&<button className="btn" onClick={()=>{choose(j.artifact_id);track(j);select(3)}}>查看检查</button>}</article>)}
   {project.mode==='code'&&<><h3>复制代码工程</h3><p>保留源文件、风格包和确认依据，独立生成预览与成片。</p>
   <div className="continuity-row"><input aria-label="新版本名" value={name} placeholder="输入新版本名" onChange={e=>rename(e.target.value)}/>
   <button className="btn" disabled={!name.trim()} onClick={()=>void run(async()=>{await callCapability('media.workbench.project.duplicate',{workspace_root:workspace,source_project_id:project.id,name:name.trim()});refresh();return '已建立独立工程，请从项目库打开。'})}>创建副本</button></div></>}
  </>}
  {tab===1&&<>
   <h3>已确认的设计</h3><p>绑定单个文件或片段可单独追踪。留空将核对整体工程，变化后需重新确认。</p>
   {assignments.map(p=><article key={p.key}><div><strong>{p.seconds}s　{p.label}</strong><small>{p.changed?'依据变更，需复核':'已确认'}　{p.source||p.clip||'整体工程'}{p.scope?' · '+p.scope:''}</small></div>
    <button className="btn" onClick={()=>{mark(p);other(p.sample||'');if(p.sample&&!data?.references?.[p.sample])fail('已确认样片已移动或摘要不匹配，请恢复样片后再对照。')}}>对照</button>
    <button className="btn" onClick={()=>save('release',{point:p},'已解除该项保护')}>解除</button></article>)}
   <label>确认内容<input value={point.label} placeholder="例如，顶部轨道标志与主标题居中" onChange={e=>mark({...point,label:e.target.value})}/></label>
   <div className="continuity-row">{number('时间点（秒）',point.seconds,seconds=>mark({...point,seconds}))}
    {project.mode==='code'?<label>绑定工程相对路径<input value={point.source||''} placeholder="reel/stage.cjs" onChange={e=>mark({...point,source:e.target.value,scope:e.target.value?point.scope:''})}/></label>:
     <label>绑定时间线片段<select value={point.clip||''} onChange={e=>mark({...point,clip:e.target.value})}><option value="">整体工程</option>{data?.tracks?.flatMap(t=>t.clips?.map(c=><option key={c.id} value={c.id}>{t.name} · {c.text||c.id}</option>))}</select></label>}
   </div>
   {project.mode==='code'&&point.source&&<label>仅保护指定内容（可选）<input value={point.scope||''} maxLength={256} placeholder="/layers/logo 或 #logo" onChange={e=>mark({...point,scope:e.target.value})}/><small>留空保护整个文件。JSON 用 /layers/logo，代码用 #logo，需在区段前后独立写入 // @begin logo 和 // @end logo。</small></label>}
   <label>要保护的样片<select value={base||film?.artifact_id||''} onChange={e=>choose(e.target.value)}>
    {!videos.length&&<option value="">仅记录确认依据，当前无成片</option>}
    {videos.map(v=><option key={v.artifact_id} value={v.artifact_id}>{v.title||v.artifact_id}</option>)}</select></label>
   <button className="btn btn-primary" disabled={!point.label.trim()} onClick={()=>save('confirm',{point:{...point,key:point.key||newKey(),sample:film?.artifact_id}},'已保存当前依据')}>{point.key?'重新确认当前版本':'确认并保护'}</button>
   {point.key&&<button className="btn" onClick={()=>mark(blankPoint)}>取消编辑</button>}
   <h3>同时间点对照</h3>
   <div className="continuity-row">{main()}{movie(replacement,other,'对照样片')}</div>
   {film&&alt&&film!==alt?<><div className="continuity-players">
     {[film,alt].map((a,i)=><ArtifactVideo key={a.artifact_id+retry} workspace={workspace} artifact={a} player={i?right:left} initialSeconds={point.seconds} label={i?'对照版本':'当前版本'} onRetry={()=>bump(retry+1)} onTime={time=>{if(!i&&right.current&&Math.abs(right.current.currentTime-time)>.13)right.current.currentTime=time}}/>)}
    </div>
    <button className="btn" onClick={()=>{for(const v of [left.current,right.current])if(v){v.currentTime=point.seconds;v.muted=v===right.current;void v.play().catch(e=>fail(String(e)))}}}>从确认点同步播放</button>
    <button className="btn" onClick={()=>{left.current?.pause();right.current?.pause()}}>一起暂停</button>
    <h3>局部替换画面</h3><p>从对照样片开头取画面，保留当前原声。自动匹配帧率并等比缩放，比例不同会补黑边，低分辨率样片放大后可能变模糊。</p>
    <div className="continuity-row">{number('起点（秒）',point.seconds,seconds=>mark({...point,seconds}))}{number('终点（秒）',end,until)}
    <button className="btn" disabled={end<=point.seconds} onClick={()=>save('patch',{base:film.artifact_id,replacement,from:point.seconds,to:end},'修订版已单独保存，原片未改动')}>生成修订版</button></div>
   </>:<p>选择两份不同的视频，即可同步预览或替换画面。</p>}
  </>}
  {tab===2&&<>
   <h3>分段播报</h3><p>为每次到站保存独立的确认音频和声音要求。混音直接使用已录制的音频，叠加在原声上。</p>
   {record.cues?.map(v=><article key={v.id}><div>{v.at}s　{v.text}<small>{v.voice} · {v.mood}</small></div><button className="btn" onClick={()=>voice(v)}>编辑</button><button className="btn" onClick={()=>save('remove_cue',{cue:v},'已移除播报')}>移除</button></article>)}
   <label>台词及读音<input value={cue.text} onChange={e=>voice({...cue,text:e.target.value})}/></label>
   <div className="continuity-row">{([['voice','音色'],['mood','情绪']] as const).map(([k,l])=><label key={k}>{l}<input value={cue[k]} onChange={e=>voice({...cue,[k]:e.target.value})}/></label>)}</div>
   <label>确认音频路径<input placeholder="audio/幸福坝.m4a" value={cue.file} onChange={e=>voice({...cue,file:e.target.value})}/></label>
   <div className="continuity-row">{number('入点（秒）',cue.at,at=>voice({...cue,at}))}{number('前停顿（秒）',cue.pause,pause=>voice({...cue,pause}),0,60)}
    {number('人声 dB',cue.gain,gain=>voice({...cue,gain}),-48,12)}{number('原声压低 dB',cue.duck,duck=>voice({...cue,duck}),-48,0)}</div>
   <button className="btn" disabled={!cue.text.trim()} onClick={()=>save('cue',{cue:{...cue,id:cue.id||newKey()}},'已保存播报')}>{cue.id?'更新这一段':'添加播报'}</button>
   {cue.id&&<button className="btn" onClick={()=>voice(blankCue)}>取消编辑</button>}
   <div className="continuity-row">{main()}<button className="btn btn-primary" disabled={!film||!record.cues?.length} onClick={()=>save('mix',{base:film.artifact_id},'已另存混音版，画面未重编码')}>生成混音版</button></div>
  </>}
  {tab===3&&<>
   <h3>原件复检</h3>{main()}
   {film?<p>{qaStatusView([film]).label}　{film.quality_report?.warnings?.join(' · ')}</p>:<p>尚无已登记的成片。</p>}
   <div className="continuity-row"><label>检查范围<select value={mode} onChange={e=>inspect(e.target.value)}><option value="direct">文件预检</option><option value="standard">标准抽查与响度</option><option value="deep">精审 · 完整解码</option></select></label>
    <button className="btn btn-primary" disabled={!film||!!task&&!finished(task)} onClick={startCheck}>检查原件</button></div>
   <p>仅精审更新成片质检结论。文件异常或检查中断后，可选同一原件重新检查。</p>
   {task&&(!finished(task)||selectedTask)&&<article><div>{task.message}<small>{task.artifact_id} · {task.progress}%</small></div>
    {!finished(task)&&<button className="btn" onClick={()=>void run(async()=>{await callCapability('media.workbench.render.cancel',{workspace_root:workspace,job_id:task.job_id});return '已请求停止'})}>取消检查</button>}</article>}
   {report?.checks?.map((v,i)=><p key={i}>{({passed:'通过',warning:'提醒',failed:'未通过',skipped:'跳过'} as Record<string,string>)[v.status]}　{v.detail}</p>)}
   <div className="continuity-evidence">{report?.evidence?.map((v,i)=><figure key={i}>
     {v.thumbnail&&<img src={'data:image/jpeg;base64,'+v.thumbnail} alt={v.kind+'画面'}/>}
     <figcaption>{v.seconds.toFixed(2)} 秒 · {v.kind}<small>{v.region}</small></figcaption>
   </figure>)}</div>
   {key&&film&&<><h3>精审提醒复核</h3><p>记录仅适用于相同成片与提醒，不改变质检结论。</p>
   {reviewed&&<p>已复核 · {reviewed.note}　{new Date(reviewed.at).toLocaleString()}</p>}
   <label>复核理由<input value={reason} placeholder="例如，片尾有意停留，便于阅读站名" onChange={e=>explain(e.target.value)}/></label>
   <button className="btn" disabled={!reason.trim()||!!task&&!finished(task)} onClick={()=>save('review',{note:reason,base:film.artifact_id,fingerprint:key},'复核理由已记录')}>记录复核理由</button></>}
  </>}
  {tab===4&&<>
   <h3>仅归档，不发起审查</h3><p>关联工作区内已交付的文件，保存路径、版本和文件摘要。不会发布或改写原件。</p>
   <label>版本名<input value={edition} placeholder="第五版" onChange={e=>title(e.target.value)}/></label>
   {Object.entries({master:'母版视频（必填）',mobile:'手机版视频',cover:'封面',copy:'发布文案'}).map(([key,name])=><label key={key}>{name}<input value={files[key]||''} placeholder="填写工作区内文件路径" onChange={e=>archive({...files,[key]:e.target.value})}/></label>)}
   <button className="btn btn-primary" disabled={!files.master||!edition.trim()} onClick={()=>save('archive',{note:edition,files},'已归档，未进行平台质检')}>归档交付记录</button>
   {record.deliveries?.slice().reverse().map(d=><article key={d.created}><div><strong>{d.label} · {d.inspection}</strong>{Object.values(d.files).map(path=><small key={path}>{path}</small>)}</div></article>)}
  </>}
  </fieldset>}
  </div><footer role="status">{busy?'处理中…':notice||'确认、声音和交付记录随项目保存。'}</footer>
 </>;
}
