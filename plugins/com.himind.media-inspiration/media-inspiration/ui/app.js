import {createTrends} from './trends.js?v=0.4.1';
import {createReview} from './review.js?v=0.4.1';
const host = window.__TAURI__?.core?.invoke ?? window.__TAURI_INTERNALS__?.invoke;
const ROOT = document.querySelector('#app');
const WORKFLOW = 'com.himind.media.workflow.daily-inspiration';
const UI_VERSION = '0.4.1';
const state = {workspace:'', profileId:'', config:{profiles:[],sources:[],subscriptions:[]}, view:'today', digests:[], digest:null, ideas:[], selected:'', copyId:'', notice:'', error:'', busy:'', runId:'', runStatus:'', schedule:null, historyFilter:'saved', assets:null};
const pathLabels = {short_montage:'音乐短片',explainer:'讲解 / 科普',drama:'短剧',source_cut:'素材剪辑',mv:'MV',style_transfer:'参考风格'};
const compactWindow = matchMedia('(max-width: 760px)');
let detailOpen = false;
let timer;
let resumePoll = false;
window.HiMindView?.onVisibilityChange?.(visible => {
  if (visible && resumePoll) void pollRun();
});
let generation = 0;
const expandedSections = new Set(['rationale']);
const scrollPositions = new Map();
const readLocal = key => { try { return localStorage.getItem(key)||''; } catch { return ''; } };
const writeLocal = (key,value) => { try { value ? localStorage.setItem(key,value) : localStorage.removeItem(key); } catch {} };
const runKey = () => `inspiration.run:${state.workspace}:${state.profileId}`;
const profile = () => state.config.profiles.find(p=>p.id===state.profileId);
const safe = value => String(value??'');
function el(tag,attrs={},children=[]) {
  const node=document.createElement(tag);
  for(const [key,value] of Object.entries(attrs)) {
    if(key.startsWith('on')) node.addEventListener(key.slice(2),value);
    else if(key==='class') node.className=value;
    else if(['checked','disabled','selected','required'].includes(key)) node[key]=Boolean(value);
    else if(value!==undefined && value!==null) node.setAttribute(key,safe(value));
  }
  for(const child of [children].flat(Infinity)) if(child!==undefined && child!==null) node.append(child instanceof Node?child:document.createTextNode(safe(child)));
  return node;
}
function button(label,fn,cls='',disabled=false) { return el('button',{type:'button',class:cls,disabled:disabled||Boolean(state.busy),onclick:fn},label); }
function field(label,name,value,opts={}) {
  const {wide,multiline,...attrs}=opts;
  return el('label',{class:`field ${wide?'wide':''}`},[el('span',{},label),el(multiline?'textarea':'input',{name,value:multiline?undefined:value,type:attrs.type||'text',required:attrs.required??true,...attrs},multiline?value:[])]);
}
function select(name,value,items,change) {return el('select',{name,disabled:Boolean(state.busy),'aria-label':name==='profile_id'?'创作配置':name,onchange:change},items.map(i=>el('option',{value:i.value,selected:i.value===value},i.label)));}
function submit(label='保存') {return el('button',{type:'submit',disabled:Boolean(state.busy)},label);}
function form(fn,children,cls='stack') {return el('form',{class:cls,onsubmit:event=>{event.preventDefault();const data=new FormData(event.currentTarget);const values=Object.fromEntries(data);void action('正在保存',()=>fn(values,data));}},children);}
function list(items) { return el('ul',{},items.map(i=>el('li',{},i))); }
function disclosure(label,children,key,cls='') {
  return el('details',{class:`detail-section ${cls}`,'data-disclosure':key,open:expandedSections.has(key)?'':undefined,ontoggle:event=>{
    if(event.currentTarget.open) expandedSections.add(key);else expandedSections.delete(key);
  }},[el('summary',{},label),el('div',{class:'section-body'},children)]);
}
async function cap(id,input={}) { if(!host) throw new Error('请从生产 Agent 的内容灵感入口打开。');return host('invoke_plugin_view_capability',{capabilityId:id,input:{workspace_root:state.workspace,...input}}); }
async function action(label,fn) {
  if(state.busy) return;
  state.busy=label;state.error='';state.notice='';render();
  try { await fn(); } catch(error) { state.error=error instanceof Error?error.message:safe(error); }
  finally {state.busy='';render();}
}
async function loadConfig() {
  state.config=await cap('media.inspiration.config.get');
  if(!profile()) state.profileId=state.config.profiles[0]?.id||'';
  writeLocal(`inspiration.profile:${state.workspace}`,state.profileId);
}
async function loadDigests() {
  if(!state.profileId) {state.digests=[];state.ideas=[];state.digest=null;return;}
  const loaded=await cap('media.inspiration.digest.list',{profile_id:state.profileId});state.digests=loaded.digests||[];
  const latest=state.digests[0];
  if(latest) await openDigest(latest.id,latest.revision);else {state.digest=null;state.ideas=[];state.selected='';}
}
async function openDigest(id,revision) {
  const loaded=await cap('media.inspiration.digest.get',{id,...(revision?{revision}:{}),profile_id:state.profileId});
  state.digest=loaded.digest;state.ideas=loaded.ideas||[];state.selected=state.ideas.find(v=>v.feedback.state!=='ignored')?.idea.id||'';state.copyId='';state.assets=null;
}
async function loadHistory() {
  const result=await cap('media.inspiration.idea.list',{profile_id:state.profileId,...(state.historyFilter?{feedback:state.historyFilter}:{})});
  state.ideas=result.ideas||[];state.selected=state.ideas[0]?.idea.id||'';state.copyId='';state.assets=null;
}
function scheduleId() {let n=2166136261;for(const c of state.workspace+'|'+state.profileId) {n^=c.charCodeAt(0);n=Math.imul(n,16777619);}return `inspiration-${(n>>>0).toString(16)}-${state.profileId.slice(0,24)}`;}
async function loadSchedule() {
  const result=await host('list_schedules');state.schedule=(result.schedules||[]).find(s=>s.id===scheduleId())||null;
  if(state.schedule&&(state.schedule.target_id!==WORKFLOW||state.schedule.input?.workspace_root!==state.workspace||state.schedule.input?.profile_id!==state.profileId)) throw new Error('定时标识与现有计划冲突，请在 Agent 定时任务中处理。');
}
async function switchProfile(id) {
  trends.suspend();
  detailOpen=false;
  generation++;clearTimeout(timer);state.profileId=id;state.runId=readLocal(runKey());state.runStatus='';state.schedule=null;state.copyId='';
  writeLocal(`inspiration.profile:${state.workspace}`,id);
  if(state.view==='history') await loadHistory();else await loadDigests();
  state.focusedRun=readLocal(runKey()+':focused')==='1';
  await loadSchedule();if(state.view==='hot')await trends.enter();if(state.runId) void pollRun();
}
async function startRun(itemIds=[]) {
  if(!Array.isArray(itemIds))itemIds=[];
  const input={workspace_root:state.workspace,profile_id:state.profileId,...(itemIds.length?{item_ids:itemIds}:{})};
  const preflight=await host('preflight_workflow_run',{packageId:WORKFLOW,input});
  if(preflight.ready!==true) throw new Error(`每日灵感尚未就绪：${(preflight.blockers||[]).map(v=>typeof v==='string'?v:v.message||JSON.stringify(v)).join('；')}`);
  const started=await host('start_workflow_run',{packageId:WORKFLOW,input});
  state.runId=started.run?.run_id||started.run_id||'';
  if(!state.runId) throw new Error('工作流未返回运行标识，请检查 Agent 工作流记录。');
  state.focusedRun=itemIds.length>0;writeLocal(runKey()+':focused',state.focusedRun?'1':'');
  state.runStatus='queued';writeLocal(runKey(),state.runId);state.notice='已开始采集与生成，关闭窗口后仍可恢复查看。';void pollRun();
}
async function pollRun() {
  const token=generation,id=state.runId;
  clearTimeout(timer);
  resumePoll = window.HiMindView?.visible === false;
  if(!id || resumePoll) return;
  try {
    const snapshot=await host('get_workflow_run',{runId:id});
    if(token!==generation||id!==state.runId) return;
    state.runStatus=snapshot.run?.status||'unknown';
    if(state.runStatus==='succeeded') {
      writeLocal(runKey(),'');state.runId='';state.notice=state.focusedRun?'所选热点已生成灵感，可采用到创作台。':'每日灵感已生成并归档。';
      if(state.focusedRun){state.view='history';state.historyFilter='';writeLocal(`inspiration.historyFilter:${state.workspace}`,'all');writeLocal(`inspiration.view:${state.workspace}`,'history');}
      state.focusedRun=false;writeLocal(runKey()+':focused','');
      if(state.view==='history') await loadHistory();else await loadDigests();
    } else if(['failed','canceled'].includes(state.runStatus)) {
      state.error=`本次生成${state.runStatus==='failed'?'失败':'已取消'}，输入与已归档版本已保留。可查看运行记录后重新生成。`;
    } else if(state.runStatus==='waiting') state.notice='生成正在等待 Agent 处理，请在工作流中心查看。';
    else timer=setTimeout(()=>void pollRun(),3000);
    render();
  } catch(error) {if(token===generation) {state.error=`读取运行状态失败：${safe(error)}。运行标识已保留，可重试查询。`;render();}}
}
function copyKey(view) {return `inspiration.copy:${state.workspace}:${state.profileId}:${view.idea.id}:${view.idea.revision}`;}
function selectedCopy(view) {
  const candidates=view.idea.copy_candidates||[],saved=state.copyId||readLocal(copyKey(view));
  if(candidates.some(copy=>copy.id===saved)) return saved;
  const pending=(view.adoptions||[]).filter(a=>a.state==='prepared'&&a.idea_revision===view.idea.revision).sort((a,b)=>safe(b.created_at).localeCompare(safe(a.created_at)))[0];
  return candidates.find(copy=>copy.id===pending?.copy_id)?.id||candidates[0]?.id;
}
async function adopt(view) {
  const idea=view.idea,copyId=selectedCopy(view);
  writeLocal(copyKey(view),copyId);
  const prepared=await cap('media.inspiration.adoption.prepare',{idea_id:idea.id,idea_revision:idea.revision,copy_id:copyId,profile_id:state.profileId});
  let receipt;
  try {receipt=await cap('media.workbench.creative.import-seed',{adoption_id:prepared.adoption_id,idea_seed:prepared.idea_seed});}
  catch(error) {throw new Error(/capability not found|not allowed/.test(safe(error))?'创作台暂不可用，所选文字已保留。恢复后可再次采用。':'采用尚未完成，所选文字已保留。请重试，或在 Agent 中查看记录。');}
  await cap('media.inspiration.adoption.complete',{adoption_id:prepared.adoption_id,receipt});
  const refreshed=await cap('media.inspiration.idea.get',{idea_id:idea.id,idea_revision:idea.revision,profile_id:state.profileId});
  state.ideas=state.ideas.map(v=>v.idea.id===idea.id?refreshed:v);state.notice=`已采用到创作稿 ${receipt.creative_id}。`;
}
function sourceLink(item) {
  let url;try {url=new URL(item.url);if(!['http:','https:'].includes(url.protocol)) url=null;}catch{}
  return el('div',{class:'source'},[
    url?button(item.title,()=>void action('正在打开来源',()=>host('open_external_url',{url:url.href})),'link'):el('strong',{},item.title),
    el('p',{class:'meta'},`${item.published_at?`发布于 ${item.published_at.slice(0,10)}`:'发布时间未知'} · ${item.metric_scope||'来源线索，未声明平台排名'}`),
  ]);
}
function assetResults() {
  if(!state.assets) return null;
  return el('div',{class:'stack'},Object.entries(state.assets).map(([kind,result])=>{
    const items=result.items||result.assets||[];
    return el('div',{},[el('h3',{},kind==='video'?'视频候选':'BGM 素材候选'),items.length?list(items.map(item=>item.title||item.name||item.filename||'未命名素材')):el('p',{class:'muted'},'没有找到匹配素材，可调整检索词。')]);
  }));
}
function detail(view) {
  if(!view) return el('section',{class:'panel empty'},[el('h2',{},'选择一条灵感'),el('p',{},'查看来源与主副标题，选择后交给创作台。')]);
  const idea=view.idea,chosen=selectedCopy(view);
  const adopted=(view.adoptions||[]).find(a=>a.state==='completed'&&a.idea_revision===idea.revision&&a.copy_id===chosen);
  const music=(view.sources||[]).filter(i=>idea.music_refs?.includes(i.id));
  return el('article',{id:'idea-detail',class:'panel detail','aria-labelledby':'idea-detail-title','data-idea-id':idea.id},[
    el('div',{class:'detail-heading'},[
      compactWindow.matches?button('返回灵感列表',()=>{detailOpen=false;render();const target=document.querySelector(`[data-focus="idea-${CSS.escape(state.selected)}"]`);target?.focus({preventScroll:true});target?.scrollIntoView({block:'nearest'});},'back'):null,
      el('div',{class:'row between'},[el('span',{class:'meta'},`${pathLabels[idea.creative_path]||idea.creative_path} · ${idea.duration_seconds} 秒`),el('span',{class:'meta'},`候选版本 ${idea.revision}`)]),el('h2',{id:'idea-detail-title',tabindex:'-1','data-focus':'detail-title'},idea.title),
    ]),
    el('div',{class:'detail-body','data-scroll-key':`detail:${state.profileId}:${idea.id}:${idea.revision}`,tabindex:'0','aria-label':'灵感详情内容'},[
      disclosure('创作角度与推荐理由',[el('p',{},idea.angle),el('p',{},idea.why_now),el('p',{class:'muted'},idea.why_relevant)],'rationale'),
      el('fieldset',{},[el('legend',{},'选择主副标题'),...(idea.copy_candidates||[]).map(copy=>el('label',{class:'copy'},[el('input',{type:'radio',name:'copy',value:copy.id,'data-focus':`copy-${copy.id}`,checked:copy.id===chosen,disabled:Boolean(state.busy),onchange:()=>{state.copyId=copy.id;writeLocal(copyKey(view),copy.id);render();}}),el('span',{},[el('strong',{},copy.main),el('span',{class:'muted'},copy.sub)])]))]),
      el('div',{class:'detail-sections divider'},[
        disclosure(`素材与音乐 · ${music.length?'有音乐参考':'未选 BGM'}`,[list(idea.asset_queries||[]),music.length?el('div',{},music.map(sourceLink)):el('p',{class:'muted'},'尚未选择 BGM，请在素材库确认音频与授权。'),button('打开素材库',()=>void action('正在打开素材库',()=>host('open_plugin_view',{pluginId:'com.himind.media-library',viewId:'media-library.browse'})))],'assets'),
        disclosure(`内容来源 · ${(idea.source_refs||[]).length} 条`,(view.sources||[]).filter(i=>idea.source_refs.includes(i.id)).map(sourceLink),'sources'),
        (idea.uncertainties||[]).length?disclosure(`待核实 · ${idea.uncertainties.length} 项`,[list(idea.uncertainties)],'uncertainties','warning'):null,
      ]),
    ]),
    el('div',{class:'detail-footer'},[el('div',{class:'row detail-actions'},[
      button(adopted?'已采用此版文字':'采用到创作台',()=>void action('正在采用',()=>adopt(view)),'primary',Boolean(adopted)),
      adopted?button('打开创作台',()=>void action('正在打开创作台',()=>host('open_plugin_view',{pluginId:'com.himind.media-workbench',viewId:'media-workbench-projects'}))):null,
      button(view.feedback.state==='saved'?'取消收藏':'收藏',()=>void action('正在保存反馈',async()=>{const feedback=view.feedback.state==='saved'?'neutral':'saved';await cap('media.inspiration.feedback.set',{idea_id:idea.id,profile_id:state.profileId,feedback});view.feedback.state=feedback;if(state.view==='history') await loadHistory();})),
      button(view.feedback.state==='ignored'?'恢复灵感':'忽略',()=>void action('正在保存反馈',async()=>{const feedback=view.feedback.state==='ignored'?'neutral':'ignored';await cap('media.inspiration.feedback.set',{idea_id:idea.id,profile_id:state.profileId,feedback});view.feedback.state=feedback;if(state.view==='history') await loadHistory();else if(feedback==='ignored') state.selected=state.ideas.find(v=>v.feedback.state!=='ignored')?.idea.id||'';})),
    ]),adopted?el('p',{class:'meta'},`创作稿 ${adopted.creative_id} · 正式文字在创作台继续编辑`):null]),
  ]);
}
function chooseIdea(id,focusDetail=compactWindow.matches) {
  state.selected=id;state.copyId='';state.assets=null;detailOpen=true;render();
  const body=document.querySelector('.detail-body');if(body) body.scrollTop=0;
  const target=focusDetail?document.querySelector('[data-focus="detail-title"]'):document.querySelector(`[data-focus="idea-${CSS.escape(id)}"]`);
  target?.focus({preventScroll:true});
}
function ideasPage() {
  const visible=state.view==='history'?state.ideas:state.ideas.filter(v=>v.feedback.state!=='ignored');
  const showDetail=!compactWindow.matches||detailOpen;
  return el('div',{class:'stack ideas-page'},[
    el('div',{class:'row between'},[
      state.view==='today'?el('div',{class:'row'},[el('h2',{},state.digest?`${state.digest.report_date} 灵感`:'每日灵感'),state.digests.length?select('灵感日期',state.digest?`${state.digest.id}:${state.digest.revision}`:'',state.digests.map(d=>({value:`${d.id}:${d.revision}`,label:`${d.report_date} · 第 ${d.revision} 版`})),e=>void action('正在读取历史',()=>{const [id,revision]=e.target.value.split(':');return openDigest(id,Number(revision));})):null]):el('div',{class:'row'},[el('h2',{},'历史收藏'),select('筛选',state.historyFilter,[{value:'saved',label:'收藏'},{value:'ignored',label:'已忽略'},{value:'',label:'全部灵感'}],e=>void action('正在读取历史',async()=>{state.historyFilter=e.target.value;writeLocal(`inspiration.historyFilter:${state.workspace}`,state.historyFilter||'all');await loadHistory();}))]),
      el('div',{class:'row toolbar-actions'},[state.view==='today'?el('span',{class:'meta quantity'},`本期 ${state.digest?.idea_ids?.length??visible.length} 条 / 每日目标 ${profile()?.daily_limit||6} 条`):null,button('刷新',()=>void action('正在刷新',()=>state.view==='history'?loadHistory():loadDigests()))]),
    ]),
    state.view==='today'&&state.digest?el('details',{class:'digest-summary'},[el('summary',{},'本期概览'),el('p',{class:'muted'},state.digest.summary)]):null,
    !visible.length?el('section',{class:'panel empty'},[el('h2',{},state.view==='history'?'暂无符合条件的灵感':'还没有可查看的灵感'),el('p',{},state.view==='history'?'选择其他筛选，或在灵感详情中收藏。':'先配置来源，再生成本期灵感。来源不足时会保留说明。')]):el('div',{class:'workspace'},[
      compactWindow.matches&&detailOpen?null:el('aside',{class:'idea-list','aria-label':'灵感列表','data-scroll-key':`list:${state.profileId}:${state.view}`},visible.map((view,index)=>el('button',{type:'button','data-focus':`idea-${view.idea.id}`,'aria-controls':'idea-detail','aria-pressed':view.idea.id===state.selected&&!compactWindow.matches,onclick:()=>chooseIdea(view.idea.id),onkeydown:event=>{
        const next=({ArrowDown:Math.min(index+1,visible.length-1),ArrowUp:Math.max(index-1,0),Home:0,End:visible.length-1})[event.key];
        if(next===undefined) return;event.preventDefault();chooseIdea(visible[next].idea.id);document.querySelector(`[data-focus="idea-${CSS.escape(state.selected)}"]`)?.scrollIntoView({block:'nearest'});
      }},[el('span',{class:'idea-number','aria-hidden':'true'},String(index+1).padStart(2,'0')),el('span',{class:'idea-list-text'},[el('strong',{},view.idea.title),el('span',{class:'meta'},`${pathLabels[view.idea.creative_path]||view.idea.creative_path} · ${view.idea.duration_seconds} 秒${view.feedback.state==='saved'?' · 已收藏':''}`)])]))),
      showDetail?detail(visible.find(v=>v.idea.id===state.selected)):null,
    ]),
  ]);
}
function configPage() {
  const p=profile(),subscriptions=state.config.subscriptions.filter(s=>s.profile_id===state.profileId),subscribed=new Set(subscriptions.flatMap(s=>s.source_ids));
  const schedule=state.schedule,parts=schedule?.cron.split(' ')||['0','9'];
  return el('div',{class:'config'},[
    el('section',{class:'panel'},[
      el('h2',{},'创作偏好'),
      form(async v=>{await cap('media.inspiration.profile.upsert',{profile:{...p,name:v.name,positioning:v.positioning,tone:v.tone,keywords:v.keywords.split(/[，,\n]/).map(s=>s.trim()).filter(Boolean),exclude_keywords:v.exclude_keywords.split(/[，,\n]/).map(s=>s.trim()).filter(Boolean),creative_path:v.creative_path,duration_seconds:Number(v.duration_seconds),daily_limit:Number(v.daily_limit)}});await loadConfig();state.notice='创作偏好已保存。';},[
        field('名称','name',p.name),field('内容定位','positioning',p.positioning,{multiline:true}),field('表达语气','tone',p.tone,{multiline:true,required:false}),field('关注词（逗号分隔）','keywords',(p.keywords||[]).join('，'),{required:false}),field('排除词（逗号分隔）','exclude_keywords',(p.exclude_keywords||[]).join('，'),{required:false}),
        el('label',{class:'field'},[el('span',{},'默认创作路径'),select('creative_path',p.creative_path,Object.entries(pathLabels).map(([value,label])=>({value,label})))]),
        el('div',{class:'fields'},[field('默认时长（秒）','duration_seconds',p.duration_seconds,{type:'number',min:1,max:300}),field('每日目标（条）','daily_limit',p.daily_limit,{type:'number',min:1,max:20})]),el('p',{class:'meta'},'来源充足时按目标生成，不足时在概览说明缺口。'),submit(),
      ]),
      el('details',{},[el('summary',{},'添加创作配置'),form(async v=>{await cap('media.inspiration.profile.upsert',{profile:{id:v.id,name:v.name,positioning:v.positioning,pillars:[],keywords:[],exclude_keywords:[],tone:'简明、具体',creative_path:'short_montage',duration_seconds:10,daily_limit:6}});await loadConfig();await switchProfile(v.id);},[field('标识（小写字母、数字和连字符）','id',''),field('名称','name',''),field('内容定位','positioning',''),submit('添加配置')])]),
    ]),
    el('section',{class:'panel'},[
      el('h2',{},'订阅来源'),
      form(async(v,data)=>{await cap('media.inspiration.subscription.upsert',{subscription:{id:subscriptions[0]?.id||`${p.id.slice(0,60)}-daily`,profile_id:p.id,source_ids:data.getAll('subscription-source'),keywords:[],window_days:Number(v.window_days)}});await loadConfig();state.notice='订阅来源已保存。';},[
        ...state.config.sources.map(s=>el('label',{class:'row'},[el('input',{type:'checkbox',name:'subscription-source',value:s.id,checked:subscribed.has(s.id)}),el('span',{},`${s.name}${s.enabled?'':'（已停用）'}`)])),
        field('内容窗口（天）','window_days',subscriptions[0]?.window_days||14,{type:'number',min:1,max:365}),submit('保存订阅'),
      ]),
      el('h3',{class:'divider'},'来源状态'),...state.config.sources.map(s=>el('div',{class:'source'},[
        el('div',{class:'row between'},[el('strong',{},s.name),el('span',{class:'badge'},s.enabled?'已启用':'已停用')]),el('p',{class:'meta'},s.url||'人工收藏与引用'),el('div',{class:'row'},[
          button('探测',()=>void action('正在探测来源',async()=>{const result=await cap('media.inspiration.source.probe',{source_id:s.id});state.notice=`${s.name}：${result.source.state}，${result.source.item_count} 条${result.source.error?' · '+result.source.error:''}`;})),
          button(s.enabled?'停用':'启用',()=>void action('正在保存来源',async()=>{await cap('media.inspiration.source.upsert',{source:{...s,enabled:!s.enabled}});await loadConfig();})),
        ]),
      ])),
      el('details',{},[el('summary',{},'添加或编辑通用来源'),form(async v=>{let mapping={};if(v.mapping.trim()) mapping=JSON.parse(v.mapping);await cap('media.inspiration.source.upsert',{source:{id:v.id,name:v.name,connector:v.connector,url:v.url,kind:v.kind,upstream_id:v.upstream_id,enabled:true,url_pattern:v.url_pattern,mapping,max_age_days:14}});await loadConfig();state.notice='来源已保存，请勾选订阅。';},[
        field('来源标识','id',''),field('来源名称','name',''),el('label',{class:'field'},[el('span',{},'连接器'),select('connector','rss',[{value:'rss',label:'RSS / Atom'},{value:'html-links',label:'网页链接'},{value:'json',label:'公开 JSON'},{value:'manual',label:'手工收藏'}])]),field('上游标识','upstream_id',''),field('内容类型（news / topic / music / reference）','kind','news'),field('公开 URL','url','',{required:false}),field('网页链接匹配规则','url_pattern','',{required:false}),field('JSON 字段映射','mapping','',{multiline:true,required:false}),submit('保存来源'),
      ])]),
    ]),
    el('section',{class:'panel'},[
      el('h2',{},'每日生成'),el('p',{class:'muted'},'由生产 Agent 定时执行，Agent 需保持运行。'),
      form(async v=>{const [hour,minute]=v.time.split(':').map(Number);await host('set_schedule',{input:{id:scheduleId(),name:`每日灵感 · ${p.name}`,kind:'workflow',target_id:WORKFLOW,cron:`${minute} ${hour} * * *`,input:{workspace_root:state.workspace,profile_id:p.id},execution:{entrypoint:'collect',exitpoint:'archived'},enabled:v.enabled==='on'}});await loadSchedule();state.notice='每日生成设置已保存。';},[
        el('label',{class:'row'},[el('input',{type:'checkbox',name:'enabled',checked:Boolean(schedule?.enabled)}),'启用每日生成']),field('执行时间（本机时区）','time',`${parts[1].padStart(2,'0')}:${parts[0].padStart(2,'0')}`,{type:'time'}),submit('保存定时设置'),schedule?el('p',{class:'meta'},`上次状态：${schedule.last_status||'尚未运行'}${schedule.last_error?' · '+schedule.last_error:''}`):null,
      ]),
    ]),
    el('section',{class:'panel'},[
      el('h2',{},'收藏内容与音乐'),form(async v=>{await cap('media.inspiration.item.import',{item:{source_id:v.source_id,title:v.title,url:v.url,summary:v.summary,published_at:v.published_at?new Date(v.published_at).toISOString():undefined}});state.notice='引用已收藏，可用于下一期灵感。';},[
        el('label',{class:'field'},[el('span',{},'手工来源'),select('source_id','',state.config.sources.filter(s=>s.connector==='manual').map(s=>({value:s.id,label:s.name})))]),field('标题 / 歌曲名','title',''),field('来源链接','url','',{required:false}),field('说明','summary','',{multiline:true,required:false}),field('真实发布时间（未知可留空）','published_at','',{type:'datetime-local',required:false}),submit('收藏引用'),
      ]),
    ]),
  ]);
}
function render() {
  if(state.view!=='hot')trends.pause();
  trends.beforeRender?.();
  const focus=document.activeElement?.getAttribute('data-focus');
  for(const node of ROOT.querySelectorAll('[data-scroll-key]')) scrollPositions.set(node.dataset.scrollKey,{top:node.scrollTop,left:node.scrollLeft});
  const selected=state.ideas.find(v=>v.idea.id===state.selected);
  ROOT.replaceChildren(el('header',{},[
    el('div',{class:'row between'},[el('div',{class:'app-identity'},[el('div',{class:'row identity-title'},[el('h1',{},'内容灵感'),el('span',{class:'meta app-version',title:'当前页面版本'},`v${UI_VERSION}`)]),el('p',{class:'meta path',title:state.workspace},state.workspace?state.workspace.split(/[\\/]/).filter(Boolean).pop():'尚未绑定创作工作区')]),el('div',{class:'row'},[
      state.config.profiles.length?select('profile_id',state.profileId,state.config.profiles.map(p=>({value:p.id,label:p.name})),e=>void action('正在切换配置',()=>switchProfile(e.target.value))):null,
      state.view!=='hot'&&state.view!=='review'?button(state.busy||'生成本期灵感',()=>void action('正在启动生成',()=>startRun()),selected&&state.view!=='config'?'':'primary',!state.profileId||!host||['queued','running','waiting'].includes(state.runStatus)):null,
    ])]),
    el('nav',{'aria-label':'灵感导航'},[{id:'today',label:'今日灵感'},{id:'hot',label:'热点'},{id:'review',label:'作品复盘'},{id:'history',label:'历史收藏'},{id:'config',label:'来源与偏好'}].map(item=>el('button',{type:'button','data-focus':`nav-${item.id}`,'aria-current':state.view===item.id?'page':undefined,disabled:Boolean(state.busy),onclick:()=>void action('正在读取',async()=>{if(item.id!=='hot')trends.pause();state.view=item.id;writeLocal(`inspiration.view:${state.workspace}`,item.id);state.selected='';state.assets=null;detailOpen=false;if(item.id==='hot')await trends.enter();else if(item.id==='review')await review.enter();else if(item.id==='history') await loadHistory();else if(item.id==='today') await loadDigests();else await loadSchedule();})},item.label))),
  ]));
  if(state.error&&!['failed','canceled'].includes(state.runStatus)) ROOT.append(el('div',{class:'message error',role:'alert'},state.error));
  if(state.notice) ROOT.append(el('div',{class:'message',role:'status'},state.notice));
  if(state.runId) {
    const statusLabel=`生成状态：${({queued:'排队中',running:'处理中',waiting:'等待处理',failed:'失败',canceled:'已取消'})[state.runStatus]||'正在查询'}`;
    const runDetails=[el('p',{class:'meta'},state.runId),button('查询状态',()=>void action('正在查询',pollRun))];
    ROOT.append(['failed','canceled'].includes(state.runStatus)
      ?el('details',{class:'message error run-status'},[el('summary',{},`${statusLabel} · 输入与已归档版本已保留；查看记录后可重试`),...runDetails])
      :el('div',{class:'message warning run-status'},[el('span',{role:'status'},statusLabel),...runDetails]));
  }
  ROOT.append(el('main',{id:'content',class:state.view==='config'?'config-view':'ideas-view','data-scroll-key':`main:${state.profileId}:${state.view}`,'aria-busy':Boolean(state.busy)},[
    !host?el('section',{class:'panel empty'},[el('h2',{},'需要 Agent 连接'),el('p',{},'请从生产 Agent 的内容灵感入口打开。此页面不提供演示数据。')]):!state.config.profiles.length?el('section',{class:'panel empty'},[el('h2',{},'建立创作配置'),el('p',{},'选择示例后可修改定位、时长和来源。'),el('div',{class:'row'},[
      button('使用皖美拾光示例',()=>void action('正在初始化',async()=>{await cap('media.inspiration.preset.apply',{preset:'wanmei'});await loadConfig();await loadDigests();})),button('使用软件科普示例',()=>void action('正在初始化',async()=>{await cap('media.inspiration.preset.apply',{preset:'software-explainer'});await loadConfig();await loadDigests();})),
    ])]):state.view==='hot'?trends.page():state.view==='review'?review.page():state.view==='config'?configPage():ideasPage(),
  ]));
  for(const node of ROOT.querySelectorAll('[data-scroll-key]')) {const position=scrollPositions.get(node.dataset.scrollKey);if(position) {node.scrollTop=position.top;node.scrollLeft=position.left;}}
  if(focus) document.querySelector(`[data-focus="${CSS.escape(focus)}"]`)?.focus({preventScroll:true});
}
async function init() {
  if(!host) {render();return;}
  try {const ctx=await host('get_plugin_view_context');state.workspace=(ctx.workspace_root||'').trim()||(ctx.data_dir||ctx.data_root||'').trim();if(!state.workspace) throw new Error('尚未绑定创作工作区，且扩展私有数据目录不可用。');state.profileId=readLocal(`inspiration.profile:${state.workspace}`);state.historyFilter=readLocal(`inspiration.historyFilter:${state.workspace}`)==='all'?'':readLocal(`inspiration.historyFilter:${state.workspace}`)||'saved';state.view=readLocal(`inspiration.view:${state.workspace}`)||'today';if(!['today','hot','review','history','config'].includes(state.view))state.view='today';await loadConfig();await loadDigests();await loadSchedule();if(state.view==='history')await loadHistory();if(state.view==='hot')await trends.enter();if(state.view==='review')await review.enter();state.runId=readLocal(runKey());state.focusedRun=readLocal(runKey()+':focused')==='1';if(state.runId) void pollRun();}
  catch(error) {state.error=safe(error);}render();
}
const trends=createTrends({state,el,button,cap,host,action,render,select,field,form,profile,compactWindow,loadConfig,startIdeas:startRun,readLocal,writeLocal});
const review=createReview({state,el,button,cap,host,action,render,select,profile});
window.addEventListener('beforeunload',()=>clearTimeout(timer));
compactWindow.addEventListener('change',()=>{detailOpen=false;render();});
window.HiMindView?.begin('正在加载内容灵感…');
void init().then(() => window.HiMindView?.ready()).catch(error => {
  window.HiMindView?.fail(error);
  console.error(error);
});
