import {useEffect, useMemo, useRef, useState} from 'react';
import {Check, Clock3, Film, Sparkles, X} from 'lucide-react';
import {callCapability, hostInvoke} from '../api/capability';
import {UserError} from '../components/ui';
import type {CatalogOption} from '../types';
import {humanizeStyle, humanizeTemplate} from '../utils/userFacing';


function TemplateCover({template, active}: {template: CatalogOption; active: boolean}) {
  const tone = template.family === 'promo'
    ? ['#071018', '#163245']
    : template.family?.includes('map')
      ? ['#081b18', '#19433b']
      : template.family?.includes('data')
        ? ['#11172a', '#283a67']
        : ['#161b24', '#30394b'];
  return (
    <div
      className="relative flex h-[92px] items-end overflow-hidden rounded-lg p-3"
      style={{background: `linear-gradient(135deg, ${tone[0]}, ${tone[1]})`, border: `1px solid ${active ? 'var(--accent)' : 'var(--line)'}`}}
    >
      <div className="absolute inset-0 opacity-45" style={{backgroundImage: 'linear-gradient(rgba(255,255,255,.08) 1px, transparent 1px), linear-gradient(90deg, rgba(255,255,255,.06) 1px, transparent 1px)', backgroundSize: '24px 24px'}} />
      <Film size={20} style={{color: 'var(--accent)'}} />
      <div className="ml-2 min-w-0">
        <div className="truncate text-[12px] font-semibold text-white">{humanizeTemplate(template.id)}</div>
        <div className="mt-1 flex items-center gap-1 text-[11px] text-white/60">
          <Clock3 size={10} /> {template.duration_seconds ?? 12} 秒
        </div>
      </div>
      {active ? <span className="absolute right-2 top-2 flex h-5 w-5 items-center justify-center rounded-full" style={{background: 'var(--accent)', color: 'var(--accent-contrast)'}}><Check size={12} /></span> : null}
    </div>
  );
}

export function CreateDialog({open, projectFolder, systemProjectFolder, templates, styles, onClose, onCreated, onCreativeCreated, onChangeProjectFolder}: {
  open: boolean;
  projectFolder: string;
  systemProjectFolder: string;
  templates: CatalogOption[];
  styles: CatalogOption[];
  onClose: () => void;
  onChangeProjectFolder: (folder: string) => Promise<void>;
  onCreated: (projectId: string, folder: string, stage?: 'cut' | 'brief') => void;
  onCreativeCreated: (creativeId: string, folder: string) => void;
}) {
  const [name,setName]=useState(''), [idea,setIdea]=useState('');
  const [intent,setIntent]=useState('source_cut');
  const [templateId,setTemplateId]=useState(''),[styleId,setStyleId]=useState('');
  const [busy,setBusy]=useState(false),[nameError,setNameError]=useState(''),[error,setError]=useState<string|null>(null);
  const dialogRef=useRef<HTMLDivElement>(null),nameRef=useRef<HTMLInputElement>(null),busyRef=useRef(false),createdRef=useRef(false);
  const [choosingFolder, setChoosingFolder] = useState(false);
  const locked = busy || choosingFolder;
  const closeRef=useRef(onClose); closeRef.current=onClose;busyRef.current=locked;
  const readyTemplates=useMemo(()=>templates.filter(item=>item.status==='ready'),[templates]);
  const availableStyles=useMemo(()=>styles.filter(item=>!item.status||item.status==='ready'),[styles]);
  useEffect(()=>{
    if(!open)return;
    const trigger=document.activeElement as HTMLElement|null;
    createdRef.current=false;
    const background:Array<{element:HTMLElement;inert:boolean}>=[];
    for(let branch=dialogRef.current?.parentElement;branch?.parentElement;branch=branch.parentElement){
      for(const sibling of branch.parentElement.children){
        if(sibling!==branch&&sibling instanceof HTMLElement){background.push({element:sibling,inert:sibling.inert});sibling.inert=true;}
      }
      if(branch.parentElement===document.body)break;
    }
    setName('');setIdea('');setIntent('source_cut');setNameError('');setError(null);setBusy(false);
    setTemplateId(readyTemplates[0]?.id||'');setStyleId(availableStyles[0]?.id||'');
    const timer=requestAnimationFrame(()=>nameRef.current?.focus());
    const keys=(event:KeyboardEvent)=>{
      if(event.isComposing)return;
      if(event.key==='Escape'){event.preventDefault();event.stopPropagation();if(!busyRef.current)closeRef.current();return;}
      if(event.key!=='Tab'||!dialogRef.current)return;
      const items=[...dialogRef.current.querySelectorAll<HTMLElement>('button:not(:disabled),input:not(:disabled),textarea:not(:disabled),select:not(:disabled),summary')].filter(item=>item.offsetParent!==null);
      const first=items[0],last=items.at(-1);if(!first||!last)return;
      if(event.shiftKey&&document.activeElement===first){event.preventDefault();last.focus();}else if(!event.shiftKey&&document.activeElement===last){event.preventDefault();first.focus();}
    };
    document.addEventListener('keydown',keys,true);
    return()=>{cancelAnimationFrame(timer);document.removeEventListener('keydown',keys,true);for(const {element,inert} of background)element.inert=inert;requestAnimationFrame(()=>{if(!createdRef.current&&trigger?.isConnected)trigger.focus();});};
  },[open]);
  if(!open)return null;
  async function chooseProjectFolder() {
    if (locked) return;
    setChoosingFolder(true);
    setError(null);
    try {
      const choice = await hostInvoke<{path?: string}>('pick_workspace_directory');
      if (!choice?.path) return;
      await onChangeProjectFolder(choice.path);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setChoosingFolder(false);
    }
  }

  async function resetProjectFolder() {
    setChoosingFolder(true);
    setError(null);
    try {
      await onChangeProjectFolder('');
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setChoosingFolder(false);
    }
  }

  async function submit(){
    if(locked || !projectFolder)return;
    if(!name.trim()){setNameError('请输入项目名称');nameRef.current?.focus();return;}
    if(intent==='template'&&(!templateId||!styleId)){setError('请选择可用模板和风格，或选择空白项目。');return;}
    setBusy(true);setError(null);setNameError('');
    try{
      if(intent==='drama'||intent==='code_animation'){
        const result=await callCapability<{creative:{id:string}}>('media.workbench.creative.create',{workspace_root:projectFolder,title:name.trim(),brief:{title:name.trim(),topic:idea.trim(),goal:idea.trim()||name.trim(),creative_path:intent,duration_seconds:intent==='drama'?60:10}});
        if(!result.creative?.id)throw new Error('创作稿未创建，请重试。');
        createdRef.current=true;
        onCreativeCreated(result.creative.id, projectFolder);
      }else{
        const result=await callCapability<{project:{id:string}}>('media.workbench.project.create',{workspace_root:projectFolder,name:name.trim(),creative_brief:idea.trim(),...(intent==='template'?{template_id:templateId,style_id:styleId}:{mode:intent})});
        if(!result.project?.id)throw new Error('项目未创建，请重试。');
        createdRef.current=true;
        onCreated(result.project.id,projectFolder,intent==='source_cut'?'cut':'brief');
      }
      onClose();
    }catch(reason){setError(reason instanceof Error?reason.message:String(reason));}finally{setBusy(false);}
  }
  return <div className="create-project-backdrop" onClick={()=>{if(!locked)onClose();}}>
    <div ref={dialogRef} className="create-project-dialog surface" role="dialog" aria-modal="true" aria-labelledby="create-project-title" onClick={event=>event.stopPropagation()}>
      <header><h2 id="create-project-title">新建项目</h2><button type="button" className="icon-btn" aria-label="关闭新建项目" disabled={locked} onClick={onClose}><X size={16}/></button></header>
      <div className="create-project-body">
        <label>项目名称<input ref={nameRef} className="field" value={name} disabled={busy} aria-label="项目名称" aria-invalid={Boolean(nameError)} aria-describedby={nameError?'create-name-error':undefined} onChange={event=>{setName(event.target.value);if(event.target.value.trim())setNameError('');}} onKeyDown={event=>{if(event.key==='Enter'&&!event.nativeEvent.isComposing)void submit();}} placeholder="给这次创作命名"/></label>
        {nameError?<p id="create-name-error" role="alert" className="create-field-error">{nameError}</p>:null}
        <fieldset disabled={locked}>
          <legend>默认项目保存位置</legend>
          <p className="m-0 break-all text-sm text-[var(--text-primary)]" aria-live="polite">{projectFolder || '请选择保存文件夹'}</p>
          <div className="mt-2 flex flex-wrap gap-2">
            <button type="button" className="btn" onClick={() => void chooseProjectFolder()}>更改保存位置</button>
            {systemProjectFolder && projectFolder !== systemProjectFolder ? <button type="button" className="btn btn-ghost" onClick={() => void resetProjectFolder()}>恢复默认位置</button> : null}
          </div>
        </fieldset>
        <fieldset disabled={busy}><legend>创作起点</legend><div className="create-intent-options">{[{id:'source_cut',label:'素材剪辑',hint:'导入已有视频，开始剪辑'},{id:'drama',label:'AI 短剧',hint:'从故事想法生成可审阅草稿'},{id:'code_animation',label:'代码动画',hint:'从主题和数据规划动画'},{id:'blank',label:'空白项目',hint:'先保留目标，稍后组织内容'}].map(item=><button type="button" key={item.id} className="create-intent-option" aria-pressed={intent===item.id} onClick={()=>setIntent(item.id)}><strong>{item.label}</strong><span>{item.hint}</span></button>)}</div></fieldset>
        <label>创作想法（可选）<textarea className="field" rows={3} value={idea} disabled={busy} onChange={event=>setIdea(event.target.value)} placeholder="想讲什么、给谁看、希望多长"/></label>
        <details><summary>使用已有模板与风格</summary><label><input type="checkbox" checked={intent==='template'} disabled={busy} onChange={event=>setIntent(event.target.checked?'template':'blank')}/>使用模板创建</label>{intent==='template'?<div className="create-template-fields"><label>模板<select className="field" value={templateId} onChange={event=>setTemplateId(event.target.value)}>{readyTemplates.map(item=><option key={item.id} value={item.id}>{humanizeTemplate(item.id)}</option>)}</select></label><label>风格<select className="field" value={styleId} onChange={event=>setStyleId(event.target.value)}>{availableStyles.map(item=><option key={item.id} value={item.id}>{humanizeStyle(item.id)}</option>)}</select></label></div>:null}</details>
        {error?<UserError error={error} context="新建项目" compact/>:null}
      </div>
      <footer><span/><button type="button" className="btn" disabled={locked} onClick={onClose}>取消</button><button type="button" className="btn btn-primary" disabled={locked || !projectFolder} onClick={()=>void submit()}>{busy?'创建中…':'创建项目'}</button></footer>
    </div>
  </div>;
}
