// Bounded, current-first preview work. Abandoned results never enter a new feed.
export function createPreviewQueue({load,onChange=()=>{},onEvict=()=>{},concurrency=2,cacheSize=8,now=Date.now}) {
  const entries=new Map(),active=new Map();
  let targets=[],epoch=0;
  const emit=key=>onChange(key,entries.get(key));
  function discard(key){entries.delete(key);onEvict(key);}
  function cancel(job){
    if(job.controller.signal.aborted)return;
    job.controller.abort();
    if(entries.get(job.key)===job.entry)discard(job.key);
  }
  function prune(){
    for(const [key,value] of entries)if(value.expires&&value.expires<=now())discard(key);
    for(const key of entries.keys()){
      if(entries.size<=cacheSize)break;
      if(!targets.includes(key)&&!active.has(key))discard(key);
    }
  }
  function pump(){
    prune();
    for(const key of targets){
      if(active.size>=concurrency)break;
      if(entries.has(key)||active.has(key))continue;
      const entry={state:'loading'},job={key,entry,epoch,controller:new AbortController()};
      entries.set(key,entry);active.set(key,job);emit(key);
      Promise.resolve().then(()=>load(key,{signal:job.controller.signal,isCurrent:()=>targets[0]===key})).then(result=>{
        if(job.epoch!==epoch||job.controller.signal.aborted||entries.get(key)!==entry)return;
        entries.set(key,{...result,state:'ready'});emit(key);
      },error=>{
        if(job.epoch!==epoch||job.controller.signal.aborted||entries.get(key)!==entry)return;
        entries.set(key,{state:'error',message:error.message||String(error)});emit(key);
      }).finally(()=>{if(active.get(key)===job)active.delete(key);pump();});
    }
  }
  function setTargets(values){
    targets=[...new Set(values.filter(Boolean))];
    for(const job of active.values())if(!targets.includes(job.key))cancel(job);
    const first=targets[0];
    if(first&&!entries.has(first)&&!active.has(first)&&[...active.values()].filter(j=>!j.controller.signal.aborted).length>=concurrency){
      const background=[...active.values()].filter(j=>!j.controller.signal.aborted&&j.key!==first)
        .sort((a,b)=>targets.indexOf(b.key)-targets.indexOf(a.key));
      if(background[0])cancel(background[0]);
    }
    pump();
  }
  return {
    setTargets,get:key=>entries.get(key),
    retry(key){if(!active.has(key)){discard(key);pump();}},
    fail(key,message){entries.set(key,{state:'error',message});onEvict(key);emit(key);},
    reset(){epoch++;targets=[];for(const job of active.values())cancel(job);for(const key of [...entries.keys()])discard(key);},
    inspect:()=>({targets:[...targets],active:[...active.keys()],cached:[...entries.keys()]}),
  };
}
