from pathlib import Path
import json,subprocess,hashlib
from PIL import Image,ImageOps,ImageDraw

ROOT=Path(__file__).resolve().parents[1]
OUT=ROOT/'.himind/cover-brand-packs-20261125'
OUT.mkdir(parents=True,exist_ok=True)
exe=ROOT/'plugins/com.himind.video-cover/video-cover/bin/video-cover.exe'
def rpc(method,params):
    p=subprocess.run([str(exe)],input=json.dumps(dict(jsonrpc='2.0',id=1,method=method,params=params),ensure_ascii=False)+'\n',text=True,encoding='utf-8',capture_output=True,cwd=ROOT)
    if p.returncode:raise RuntimeError(p.stderr)
    v=json.loads(p.stdout)
    if v.get('error'):raise RuntimeError(v['error'])
    return v['result']
# Verification is read-only for versioned packs. Supply the existing QA source
# image in OUT/source.png; generated evidence is written only below OUT.
assert (OUT/'source.png').is_file(), 'Place a clean 3:4 QA image at '+str(OUT/'source.png')
catalog=rpc('media.cover.template.list',dict(workspace_root=str(ROOT)))
assert len(catalog['templates'])==6,catalog
assert not catalog['warnings'],catalog
(OUT/'catalog.json').write_text(json.dumps(catalog,ensure_ascii=False,indent=2),encoding='utf-8')
results=[]
for sample,title,detail in [('normal','从一间练习室出发让每份热爱被看见','记录艺术学习里的认真练习与每一次微小成长'),('long','从一间练习室出发看见热爱的力量让每一次认真练习都能在舞台绽放','记录艺术学习里的认真练习看见每一份热爱如何在日常积累中慢慢生长并走向更辽阔的未来')]:
    for t in catalog['templates']:
        if not t.get('pack_id'):continue
        ref={k:t[k] for k in ['pack_id','pack_version','style_id','brand_id','template_sha256','engine_version']}
        result=rpc('media.cover.layout.render',dict(workspace_root=str(ROOT),source_image=str(OUT/'source.png'),output_dir=str(OUT/sample),filename=t['pack_id']+'-'+t['style_id'],template_id=t['id'],title=title,detail=detail,focus_x=.5,focus_y=.5,outputs=[dict(width=1080,height=1440,format='png')],**ref))
        boxes=result['quality']['text_boxes']
        assert ''.join(b['text'] for b in boxes if b['role']=='title')==title
        assert ''.join(b['text'] for b in boxes if b['role']=='detail')==detail
        assert all(b['x']>=43.2 and b['x']+b['width']<=1036.8 and b['y']>=43.2 and b['y']+b['height']<=1324.8 for b in boxes)
        result['sample']=sample;results.append(result)
(OUT/'render-results.json').write_text(json.dumps(results,ensure_ascii=False,indent=2),encoding='utf-8')
for sample in ['normal','long']:
    items=[r for r in results if r['sample']==sample]
    board=Image.new('RGB',(5*360,480),'#eee')
    for i,r in enumerate(items):board.paste(Image.open(r['files'][0]['path']).resize((360,480)),(i*360,0))
    board.save(OUT/(sample+'-comparison.jpg'),quality=94)
print(json.dumps(dict(catalog=len(catalog['templates']),renders=len(results),geometry='passed',output=str(OUT)),ensure_ascii=False))
