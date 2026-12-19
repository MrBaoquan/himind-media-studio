import {performTrendAction,invokeTrendCapability} from './trend-actions.mjs?v=0.4.1';
import {createVideoFeed} from './feed.js?v=0.4.1';
export function createTrends({state,el,button,cap,host,action,render,select,field,form,profile,compactWindow,loadConfig,startIdeas,readLocal,writeLocal}) {
  let kind='topic', data={history:[],actions:{}}, selected='', detailOpen=false, snapshotId='', running=null, timer, schedule=null;
  let query='', videoQuery='', runGeneration=0, settingsOpen=false, settingsDraft={},contextGeneration=0,starting='';
  const cached=new Map(),reads=new Map(),loading=new Set();
  const key=suffix=>`inspiration.hot.${suffix}:${state.workspace}:${state.profileId}`;
  const labels={topic:'话题榜',video:'刷视频'};
  const fmt=value=>value?new Date(value).toLocaleString('zh-CN',{hour12:false}):'未知';
  const active=()=>running&&!['succeeded','failed','canceled'].includes(running.status);
  const entry=()=>data.snapshot?.entries?.find(e=>e.item.id===selected);
  const uuid=()=>crypto.randomUUID().replaceAll('-','');
  function scheduleId(){let n=2166136261;for(const c of state.workspace+'|'+state.profileId){n^=c.charCodeAt(0);n=Math.imul(n,16777619);}return `hot-watch-${(n>>>0).toString(16)}`;}
  function show(result){
    data=result||{history:[],actions:{}};snapshotId=data.snapshot?.id||'';
    if(!data.snapshot?.entries?.some(e=>e.item.id===selected))selected=data.snapshot?.entries?.[0]?.item.id||'';
  }
  async function load(id='',targetKind=kind){
    const token=contextGeneration,ticket=(reads.get(targetKind)||0)+1;reads.set(targetKind,ticket);loading.add(targetKind);
    try{
      const result=await cap('media.inspiration.trend.list',{profile_id:state.profileId,kind:targetKind,...(id?{id}:{})});
      if(token!==contextGeneration||reads.get(targetKind)!==ticket)return;
      cached.set(targetKind,result);if(kind===targetKind)show(result);
    }finally{if(token===contextGeneration&&reads.get(targetKind)===ticket)loading.delete(targetKind);}
  }
  async function local(label,fn){
    if(starting)return;
    const token=contextGeneration;starting=label;state.error='';state.notice='';render();
    try{await fn();}catch(error){if(token===contextGeneration)state.error=error.message||String(error);}
    finally{if(token===contextGeneration){starting='';render();}}
  }
  function readKind(targetKind){
    const token=contextGeneration;
    void load('',targetKind).catch(error=>{if(token===contextGeneration)state.error=error.message||String(error);}).finally(()=>{if(token===contextGeneration&&kind===targetKind)render();});
  }
  async function enter(){
    settingsDraft={};kind=readLocal(key('kind'))||'topic';if(!labels[kind])kind='topic';
    videoQuery=readLocal(key('videoQuery'))||profile()?.keywords?.slice(0,2).join(' ')||'热门话题';
    query=videoQuery;
    show(cached.get(kind));readKind(kind);
    const token=contextGeneration;
    void host('list_schedules').then(result=>{if(token===contextGeneration){schedule=(result.schedules||[]).find(s=>s.id===scheduleId())||null;if(kind==='topic')render();}}).catch(()=>{});
    const saved=readLocal(key('run'));if(saved){try{running=JSON.parse(saved);void poll();}catch{writeLocal(key('run'),'');}}
  }
  async function launch(slug,input,operation='explore'){
    if(active())throw new Error('当前探索仍在运行，可先查看状态或取消。');
    const token=contextGeneration,targetKind=kind;
    const scope={workspace_root:state.workspace,profile_id:state.profileId};
    if(slug!=='hot-watch'){
      await performTrendAction((id,input)=>invokeTrendCapability(host,state.workspace,id,input),scope,slug,input);
      if(token!==contextGeneration)return;
      await load('',targetKind);await loadConfig();
      state.notice=operation==='import'?'采集任务已提交，最终入库结果请同步状态。':operation==='status'?'入库状态已同步。':'探索记录已更新。';
      render();return;
    }
    const result=await host('start_workflow_run',{packageId:'com.himind.media.workflow.daily-inspiration',input:{...scope,...input},execution:{entrypoint:'hot_watch',exitpoint:'hot_watched'}});
    const id=result.run?.run_id||result.run_id;if(!id)throw new Error('未取得探索运行编号，请查看工作流记录。');
    if(token!==contextGeneration)return;
    running={id,status:'queued',operation,kind:targetKind,slug};writeLocal(key('run'),JSON.stringify(running));
    state.notice='';void poll();
  }
  async function poll(){
    clearTimeout(timer);const token=++runGeneration, run=running, profileId=state.profileId;if(!run)return;
    try{
      const result=await host('get_workflow_run',{runId:run.id});
      if(token!==runGeneration||profileId!==state.profileId||running?.id!==run.id)return;
      const previous=run.status;run.status=result.run?.status||'unknown';writeLocal(key('run'),JSON.stringify(run));
      if(['succeeded','failed','canceled'].includes(run.status)){
        writeLocal(key('run'),'');await load('',run.kind);if(run.slug==='hot-watch')await load('',run.kind==='topic'?'video':'topic');
        if(token!==runGeneration||profileId!==state.profileId)return;
        await loadConfig();if(token!==runGeneration||profileId!==state.profileId)return;
        state.notice=run.status==='succeeded'?(run.operation==='import'?'采集任务已提交，最终入库结果请同步状态。':run.operation==='status'?'入库状态已同步。':data.status?.state==='unavailable'?data.status.message:'探索记录已更新。'):'';
        if(run.status==='failed')state.error='本次热点操作失败，原有结果已保留。请检查平台连接，并在工作流中心查看运行记录。';
        render();
      }else{timer=setTimeout(()=>void poll(),2000);if(previous!==run.status)render();}
    }catch{state.error='暂时无法读取热点运行状态，运行编号已保留。可点击查询重试。';render();}
  }
  async function refresh(){
    if(kind==='topic'){const result=await cap('media.inspiration.trend.refresh',{profile_id:state.profileId});await load();await loadConfig();state.notice=result.state==='unavailable'?result.message:'热词快照已更新。';return;}
    if(!query.trim())throw new Error('请输入探索关键词。');
    writeLocal(key('videoQuery'),query.trim());
    await launch('video-search',{query:query.trim(),request_id:uuid()});
  }
  function switchKind(value,read=true){if(value===kind)return;if(value!=='video')feed.pause();kind=value;selected='';detailOpen=false;query=readLocal(key('videoQuery'))||videoQuery;writeLocal(key('kind'),kind);show(cached.get(kind));render();if(read)readKind(kind);}
  function exploreTopic(title){switchKind('video',false);query=title;render();void local('正在启动探索',refresh);}
  function choose(id){selected=id;detailOpen=true;render();const body=document.querySelector('#hot-detail .detail-body');if(body)body.scrollTop=0;if(compactWindow.matches)document.querySelector('#hot-detail h2')?.focus({preventScroll:true});}
  function openURL(url){return action('正在打开原页',()=>host('open_external_url',{url}));}
  const feed=createVideoFeed({state,el,button,select,form,cap,host,action,render,launch,reload:()=>load(snapshotId),startIdeas,readLocal,writeLocal});
  function detail(e){
    if(!e)return el('section',{class:'panel empty'},'选择左侧条目查看详情。');
    const item=e.item,snap=data.snapshot;
    const evidence=[
      el('p',{},`当前第 ${e.rank} 位${e.rank_change===undefined?' · 尚无可比较的上期记录':e.rank_change>0?` · 上升 ${e.rank_change} 位`:e.rank_change<0?` · 下降 ${-e.rank_change} 位`:' · 排名持平'}`),
      el('p',{class:'muted'},`热度值：${Number(item.metrics?.hot_value||0).toLocaleString('zh-CN')}`),
      el('p',{class:'meta'},`榜单更新时间：${fmt(snap.board_updated_at)}`),
      el('p',{class:'meta'},'公开热词榜只反映话题关注度。话题内容仍需核实，不代表事实结论。'),
    ];    return el('article',{id:'hot-detail',class:'panel detail','aria-label':'热点详情'},[
      el('div',{class:'detail-heading'},[
        compactWindow.matches?button('返回热点列表',()=>{detailOpen=false;render();const target=document.querySelector(`[data-focus="hot-${CSS.escape(selected)}"]`);target?.focus({preventScroll:true});target?.scrollIntoView({block:'nearest'});},'back'):null,
        el('h2',{'data-focus':'hot-title',tabindex:'-1'},item.title),
        el('p',{class:'meta'},`抖音 · 公开热词榜 · 观测于 ${fmt(snap.observed_at)}`),
      ]),
      el('div',{class:'detail-body','data-scroll-key':`hot-body:${item.id}`},[
        el('section',{},[el('h3',{},'热度依据'),...evidence]),
        el('section',{},[el('h3',{},'创作关联'),el('p',{class:'muted'},`按「${profile()?.name||'当前账号'}」的定位生成切入角度与主副标题。资料会随灵感保存，正式内容在创作台继续核实。`)]),

      ]),
      el('footer',{class:'detail-footer'},[el('div',{class:'row detail-actions'},[
        button('生成灵感',()=>void action('正在生成灵感',()=>startIdeas([item.id])),'primary',Boolean(active())),
        button('打开来源',()=>void openURL(item.url)),
        button('刷这个话题的视频',()=>exploreTopic(item.title),'',Boolean(active())||Boolean(starting)),
      ])]),
    ]);
  }
  function settings(){
    const parts=(schedule?.cron||'30 8 * * *').split(' ');
    return el('details',{class:'digest-summary hot-settings',open:settingsOpen?'':undefined,ontoggle:event=>{settingsOpen=event.currentTarget.open;},oninput:event=>{if(event.target.name)settingsDraft[event.target.name]=event.target.type==='checkbox'?event.target.checked:event.target.value;}},[el('summary',{},'每日探索设置'),form(async values=>{
      const [hour,minute]=values.time.split(':').map(Number);videoQuery=values.video_query.trim();
      writeLocal(key('videoQuery'),videoQuery);
      await host('set_schedule',{input:{id:scheduleId(),name:`每日热点 · ${profile().name}`,kind:'workflow',target_id:'com.himind.media.workflow.daily-inspiration',cron:`${minute} ${hour} * * *`,enabled:values.enabled==='on',input:{workspace_root:state.workspace,profile_id:state.profileId,video_query:videoQuery},execution:{entrypoint:'hot_watch',exitpoint:'hot_watched'}}});
      const result=await host('list_schedules');schedule=(result.schedules||[]).find(s=>s.id===scheduleId());settingsDraft={};state.notice='每日热点探索设置已保存。';
    },[
      el('div',{class:'fields'},[field('默认话题','video_query',settingsDraft.video_query??videoQuery,{maxlength:100}),field('执行时间','time',settingsDraft.time??`${parts[1].padStart(2,'0')}:${parts[0].padStart(2,'0')}`,{type:'time'}),el('label',{class:'row'},[el('input',{type:'checkbox',name:'enabled',checked:settingsDraft.enabled??Boolean(schedule?.enabled)}),'启用每日探索'])]),
      el('p',{class:'meta'},'Agent 保持运行时按本机时区执行。只刷新话题和相关视频，不自动入库。需要官网验证时会保留上次结果。'),
      el('button',{type:'submit',disabled:Boolean(state.busy)},'保存探索设置'),
      button('立即刷新话题与视频',()=>void action('正在启动探索',async()=>{
        const video_query=(settingsDraft.video_query??videoQuery).trim();
        if(!video_query)throw new Error('请填写默认话题。');
        await launch('hot-watch',{video_query,request_id:uuid()});
      }),'',Boolean(active())),
      schedule?el('p',{class:'meta'},`上次运行：${schedule.last_status||'尚未运行'}${schedule.last_error?' · '+schedule.last_error:''}`):null,
    ])]);
  }
  function page(){
    const items=data.snapshot?.entries||[];const status=data.status||{};
    return el('div',{class:'ideas-page hot-page'},[
      el('div',{class:'row between hot-toolbar'},[
        el('nav',{'aria-label':'热点分类'},Object.entries(labels).map(([id,label])=>el('button',{type:'button','aria-pressed':kind===id,'data-focus':'hot-kind-'+id,onclick:()=>switchKind(id)},label))),
        el('div',{class:'row'},[
          kind!=='topic'?el('input',{'aria-label':'探索关键词',value:query,placeholder:'输入探索关键词',maxlength:100,oninput:event=>{query=event.target.value;},onkeydown:event=>{if(event.key==='Enter'&&!active())void local('正在启动探索',refresh);}}):null,
          button(starting||(kind==='topic'?'刷新热词':'开始探索'),()=>void local('正在启动探索',refresh),'primary',Boolean(active())||Boolean(starting)),
          data.history?.length?select('热点快照',snapshotId,data.history.map(h=>({value:h.id,label:`${fmt(h.observed_at)} · ${h.query||'热词'} · ${h.count} 条`})),event=>void action('正在读取快照',()=>load(event.target.value))):null,
        ]),
      ]),
      kind==='topic'?settings():null,
      running&&running.status!=='succeeded'?el('div',{class:'hot-run row',role:'status'},[el('span',{},`热点操作：${({queued:'排队中',running:'进行中',waiting:'等待处理',failed:'失败',canceled:'已取消'})[running.status]||'正在查询'}`),button('查询状态',()=>void action('正在查询',poll)),active()?button('取消本次操作',()=>void action('正在取消',async()=>{await host('cancel_workflow_run',{runId:running.id});await poll();})):null]):null,
      status.state==='unavailable'?el('div',{class:'warning',role:'status'},`${status.message} 最近尝试：${fmt(status.attempted_at)}`):null,
      !items.length?el('section',{class:'panel empty'},[el('h2',{},loading.has(kind)?'正在读取热点记录…':data.snapshot?'本次没有找到结果':'还没有热点观察记录'),el('p',{},kind==='topic'?'刷新抖音公开热词，保存可追溯的榜单快照。':'从话题榜选择话题，或输入关键词探索视频。播放需要媒体库已连接抖音。')]):kind==='video'?feed.page({items,snapshot:data.snapshot,actions:data.actions,active:Boolean(active())||Boolean(starting)}):el('div',{class:'workspace hot-workspace'},[
        compactWindow.matches&&detailOpen?null:el('aside',{class:'idea-list hot-list','aria-label':'热点列表','data-scroll-key':`hot-list:${state.profileId}:${kind}`},items.map((e,index)=>el('button',{type:'button','data-focus':'hot-'+e.item.id,'aria-controls':'hot-detail','aria-pressed':e.item.id===selected,onclick:()=>choose(e.item.id),onkeydown:event=>{const i=({ArrowDown:Math.min(index+1,items.length-1),ArrowUp:Math.max(index-1,0),Home:0,End:items.length-1})[event.key];if(i!==undefined){event.preventDefault();choose(items[i].item.id);document.querySelectorAll('.hot-list button')[i]?.focus({preventScroll:true});document.querySelectorAll('.hot-list button')[i]?.scrollIntoView({block:'nearest'});}}},[
          el('span',{class:'idea-number'},String(e.rank).padStart(2,'0')),el('span',{class:'idea-list-text'},[el('strong',{},e.item.title),el('span',{class:'meta'},e.rank_change>0?`上升 ${e.rank_change} 位`:'公开热词')]),
        ]))),
        !compactWindow.matches||detailOpen?detail(entry()):null,
      ]),
    ]);
  }
  function suspend(){contextGeneration++;feed.suspend();clearTimeout(timer);runGeneration++;running=null;selected='';starting='';cached.clear();reads.clear();loading.clear();data={history:[],actions:{}};}
  window.addEventListener('beforeunload',()=>clearTimeout(timer));
  return {enter,page,suspend,pause:feed.pause,beforeRender:feed.beforeRender};
}
