import {prepareVideoPreview,invokeTrendCapability} from './trend-actions.mjs?v=0.4.1';
import {createPreviewQueue} from './preview-queue.mjs?v=0.4.1';
export function createVideoFeed({state,el,button,select,form,cap,host,action,render,launch,reload,startIdeas,readLocal,writeLocal}) {
  let items=[],snapshot=null,actions={},index=0,current='',muted=true,wantPlaying=true,visible=false,player=null,lastWheel=0,libraries=[],libraryId='',importMode='',infoOpen=false;
  const buffers=new Map();
  const pool=el('div',{class:'feed-buffer-pool','aria-hidden':'true'});document.body.append(pool);
  const navButton=(label,onclick,cls='',disabled=false)=>el('button',{type:'button',class:cls,disabled,onclick},label);
  const previews=createPreviewQueue({load:prepare,onEvict:releaseBuffer,onChange:(url,result)=>{
    if(result?.state==='ready')buffer(url,result);
    if(state.view==='hot'&&entry()?.item.url===url)updateMedia();
  }});
  const uid=()=>crypto.randomUUID().replaceAll('-','');
  const key=s=>`inspiration.feed.${s}:${state.workspace}:${state.profileId}`;
  const entry=()=>items[index];
  const statusLabel=s=>({completed:'已入库',queued:'排队中',resolving:'解析中',downloading:'下载中',importing:'入库中',pending_import:'等待入库',failed:'失败',waiting_for_login:'等待登录',cancelled:'已取消'})[s]||s||'待同步';
  function park(){if(player){player.pause();player.removeAttribute('id');pool.append(player);}player=null;}
  function stop(){park();libraries=[];importMode='';infoOpen=false;}
  function choose(next){
    if(next<0||next>=items.length)return;
    if(next===index)return;
    stop();index=next;current=entry()?.item.id||'';wantPlaying=true;render();
    document.querySelector('#video-feed')?.focus({preventScroll:true});
  }
  function prepare(url,{signal}){
    return prepareVideoPreview((id,input)=>invokeTrendCapability(host,state.workspace,id,input),url,uid(),signal);
  }
  function queuePreview(){
    previews.setTargets([index,index+1,index+2,index+3,index-1].map(i=>items[i]?.item.url));
  }
  function releaseBuffer(url){
    const saved=buffers.get(url);if(!saved)return;
    buffers.delete(url);saved.node.pause();saved.node.removeAttribute('src');saved.node.load();saved.node.remove();
    if(player===saved.node)player=null;
  }
  function buffer(url,result){
    let saved=buffers.get(url);
    if(saved?.stream!==result.url){releaseBuffer(url);saved=null;}
    if(!saved){
      const node=el('video',{src:result.url,controls:'',loop:'',playsinline:'',preload:'auto','aria-label':'当前热点视频',onplay:event=>{if(event.currentTarget===player)wantPlaying=true;else event.currentTarget.pause();},onvolumechange:event=>{if(event.currentTarget===player)muted=event.currentTarget.muted;},onerror:event=>{
        if(buffers.get(url)?.node!==event.currentTarget)return;
        previews.fail(url,'视频无法播放，请重试或打开原作品。');
      }});
      node.muted=true;pool.append(node);saved={node,stream:result.url,touched:Date.now()};buffers.set(url,saved);
    }
    saved.touched=Date.now();
    for(const [key,value] of [...buffers].sort((a,b)=>a[1].touched-b[1].touched)){
      if(buffers.size<=6)break;if(value.node!==player&&key!==url)releaseBuffer(key);
    }
    return saved.node;
  }
  function updateMedia(){
    const slot=document.querySelector('#video-feed .feed-media'),e=entry();if(!slot||!e)return;
    if(slot.dataset.url!==e.item.url)return;
    const node=media(e);if(slot.firstChild!==node)slot.replaceChildren(node);
  }
  function media(e){
    const result=previews.get(e.item.url);
    if(result?.state==='ready'){
      const ready=buffer(e.item.url,result);if(player&&player!==ready)park();player=ready;player.id='hot-player';player.muted=muted;
      const node=player;queueMicrotask(()=>{if(node.isConnected&&wantPlaying)void node.play().catch(()=>{});});return node;
    }
    return el('div',{class:'feed-placeholder',role:'status'},[
      el('strong',{},result?.state==='error'?'暂时无法播放':'正在准备视频…'),
      el('p',{class:'meta'},result?.message||'首次准备可能较慢。可继续切换，后续视频正在后台缓冲。'),
      result?.state==='error'?navButton('重试播放',()=>previews.retry(e.item.url)):null,
    ]);
  }
  async function prepareImport(mode){
    const result=await host('invoke_plugin_view_capability',{capabilityId:'media-library.repository.list',input:{}});
    libraries=(result.libraries||[]).filter(l=>l.state==='online'&&l.access_mode==='contribute');
    if(!libraries.length)throw new Error('没有在线且可写的媒体库，请先检查存储位置和权限。');
    importMode=mode;libraryId=libraries.some(l=>l.id===readLocal(key('library')))?readLocal(key('library')):libraries[0].id;
  }
  async function importItem(e,values){
    libraryId=values.library_id;writeLocal(key('library'),libraryId);
    const intentKey=key(`import:${e.item.id}:${importMode}:best:${libraryId}`);let intent=readLocal(intentKey);if(!intent){intent=uid();writeLocal(intentKey,intent);}
    const mode=importMode;
    await launch('video-import',{id:e.item.id,url:e.item.url,title:e.item.title.slice(0,220)+(mode==='audio'?' · 视频原声音轨':''),library_id:libraryId,idempotency_key:'hot-'+intent,mode},'import');
    libraries=[];importMode='';
  }
  function receipt(e,a,mode){
    const r=a?.[mode];if(!r)return null;
    return el('div',{class:'feed-receipt'},[
      el('span',{},`${mode==='audio'?'BGM':'视频'}：${statusLabel(r.status)}`),
      button('同步状态',()=>void action('正在同步',()=>launch('video-status',{id:e.item.id,job_id:r.job_id,mode},'status'))),
      r.message?el('p',{class:'meta'},r.message):null,
      button('查看媒体库',()=>void action('正在打开媒体库',()=>host('open_plugin_view',{pluginId:'com.himind.media-library',viewId:'media-library.browse'}))),
      ...(r.files||[]).filter(f=>f.library_item_id).map(f=>el('p',{class:'meta'},`媒体库条目：${f.library_item_id}`)),
    ]);
  }
  function page(values){
    if(!visible){wantPlaying=true;visible=true;}
    items=values.items;snapshot=values.snapshot;actions=values.actions||{};
    const preserved=items.findIndex(e=>e.item.id===current);if(preserved>=0)index=preserved;else{stop();index=0;current=entry()?.item.id||'';wantPlaying=true;}
    const e=entry();if(!e)return el('section',{class:'panel empty'},[el('h2',{},'还没有相关视频'),el('p',{},'从话题榜选择一个话题，或输入关键词开始探索。')]);
    const a=actions[e.item.id];queuePreview();
    return el('section',{id:'video-feed',class:`video-feed${infoOpen?' feed-details-open':''}`,tabindex:'0','aria-label':'热点视频流',onkeydown:event=>{
      if(['INPUT','TEXTAREA','SELECT','VIDEO'].includes(event.target.tagName))return;
      if(['ArrowDown','PageDown','ArrowUp','PageUp'].includes(event.key)){event.preventDefault();choose(index+(['ArrowDown','PageDown'].includes(event.key)?1:-1));}
    }},[
      el('div',{class:'feed-stage',onwheel:event=>{if(event.ctrlKey||Math.abs(event.deltaY)<30)return;event.preventDefault();if(Date.now()-lastWheel<700)return;lastWheel=Date.now();choose(index+(event.deltaY>0?1:-1));}},[
        el('div',{class:'feed-media','data-url':e.item.url},media(e)),el('span',{class:'feed-position'},`${index+1} / ${items.length}`),
        navButton('详情与入库',()=>{infoOpen=true;render();},'feed-open-info'),
        el('div',{class:'feed-switch'},[navButton('上一条',()=>choose(index-1),'',index===0),navButton('下一条',()=>choose(index+1),'',index===items.length-1)]),
      ]),
      el('article',{class:'panel detail feed-info','aria-label':'当前视频详情'},[
        el('div',{class:'detail-heading'},[navButton('返回视频',()=>{infoOpen=false;render();},'feed-back'),el('h2',{},e.item.title),el('p',{class:'meta'},`${e.author||'抖音作品'} · ${snapshot.query||'话题相关视频'}`)]),
        el('div',{class:'detail-body','data-scroll-key':`feed-info:${e.item.id}`},[
          e.item.title.length>100?el('details',{},[el('summary',{},'完整视频文案'),el('p',{},e.item.title)]):null,
          el('p',{class:'meta'},'滚轮或上下方向键切换视频。视频为话题搜索样本，未声明全站热门排名。'),
          el('p',{class:'meta'},'预览默认静音，可在播放器开启声音。BGM 入库提取视频原声，可能含对白；不做伴奏分离。'),
          receipt(e,a,'video'),receipt(e,a,'audio'),
          libraries.length?el('section',{class:'feed-import','aria-label':'确认入库'},[
            el('h3',{},importMode==='audio'?'保存这条视频的 BGM':'保存这条视频'),
            form(v=>importItem(e,v),[
              el('label',{class:'field'},[el('span',{},'目标媒体库'),select('library_id',libraryId,libraries.map(l=>({value:l.id,label:l.name})),event=>{libraryId=event.target.value;})]),
              el('p',{class:'meta'},importMode==='audio'?'保存视频原声音轨，可能含人声。公开使用授权需另行确认。':'只采集当前这条视频。公开使用授权需另行确认。'),
              el('div',{class:'row'},[el('button',{type:'submit',class:'primary',disabled:Boolean(state.busy)||Boolean(values.active)},'确认入库'),button('取消',()=>{libraries=[];importMode='';render();})]),
            ]),
          ]):null,
        ]),
        el('footer',{class:'detail-footer'},[
          el('div',{class:'row detail-actions'},[
            button('视频入库',()=>void action('正在读取媒体库',()=>prepareImport('video')),'primary',values.active),
            button('BGM 入库',()=>void action('正在读取媒体库',()=>prepareImport('audio')),'',values.active),
            button(a?.saved?'取消收藏':'收藏视频',()=>void action('正在保存',async()=>{await cap('media.inspiration.trend.video.save',{profile_id:state.profileId,id:e.item.id,saved:!a?.saved});await reload();})),
            button('生成灵感',()=>void action('正在启动生成',()=>startIdeas([e.item.id])),'',values.active||Boolean(state.runId)),
            button('打开原作品',()=>void action('正在打开来源',()=>host('open_external_url',{url:e.item.url}))),
          ]),
          el('p',{class:'meta'},`${index+1} / ${items.length} · ${index===items.length-1?'已到本次结果末尾，可换个话题。':'继续滚动查看下一条。'}`),
        ]),
      ]),
    ]);
  }
  function pause(){visible=false;wantPlaying=false;if(player)player.pause();previews.setTargets([]);}
  function suspend(){visible=false;previews.reset();stop();}
  window.addEventListener('beforeunload',suspend);
  return {page,suspend,pause,beforeRender:()=>{if(player?.isConnected&&player.readyState>0)wantPlaying=!player.paused;}};
}
