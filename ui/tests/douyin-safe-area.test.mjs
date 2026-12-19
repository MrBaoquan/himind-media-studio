import test from 'node:test';
import assert from 'node:assert/strict';
import {supportsDouyin, douyin, planDouyinText} from '../src/features/timeline/douyin-safe-area.ts';

const clip = (id, x, y, text='合肥南站') => ({id, text, track_id:id, start_frame:0, duration_frames:60, text_style:{position_x:x,position_y:y,color:'#EFC673',font_size:64}});
const build = (...clips) => ({canvas:{width:1080,height:1920},tracks:clips.map(c=>({id:c.id,role:'text',kind:'subtitle',clips:[c]}))});
const measure = (line,s) => Array.from(line).length*s.font_size;
const fit = t => planDouyinText(t,measure);
test('9:16 guide excludes header, controls, description and footer at each scale',()=>{
  assert.deepEqual(douyin.core,[96,240,768,1200]);
  for (const [x,y,w,h] of douyin.occlusions) assert.ok(x+w<=96 || x>=864 || y+h<=240 || y>=1440);
  for(const k of [.5,1,2]) assert.equal(supportsDouyin(1080*k,1920*k),true);
  for(const [width,height] of [[0,0],[1920,1080],[1080,1080]]) assert.equal(supportsDouyin(width,height),false);
});
test('adjustment is a non-mutating, idempotent batch for 4K and 1080p',()=>{
  const t=build(clip('a',.05,.01),clip('b',.95,.95));
  const before=structuredClone(t), {commands}=fit(t);
  assert.deepEqual(t,before);
  assert.equal(commands.length,2);
  t.canvas={width:2160,height:3840};assert.deepEqual(fit(t).commands,commands);
  for(const {clip:c,op} of commands){
    assert.equal(op,'update_clip');
    const s=c.text_style;assert.equal(s.color,'#EFC673');
    assert.ok(s.position_x*1080>=232 && s.position_x*1080<=728);
    assert.ok(s.position_y*1920>=288 && s.position_y*1920<=1392);
  }
  assert.equal(fit(build(...commands.map(c=>c.clip))).commands.length,0);
  t.canvas={width:1920,height:1080};assert.equal(fit(t).commands.length,0);
});
test('locked tracks, locked clips, muted tracks, captions and in-frame titles stay untouched',()=>{
  const t=build(...['a','b','c','d'].map(id=>clip(id,.95,.05)),clip('ok',.5,.5));
  t.tracks[0].locked=true;t.tracks[1].clips[0].locked=true;t.tracks[2].muted=true;t.tracks[3].role='caption';
  const r=fit(t);assert.equal(r.locked,2);assert.equal(r.commands.length,0);
});
test('shrink oversize multiline text only if it fits at a supported font size',()=>{
  const c=clip('a',.4,.05,'合肥地铁十周年'.repeat(3)+'\n2016');
  const r=fit(build(c));assert.equal(r.smaller,1);assert.equal(r.commands[0].clip.text,c.text);
  assert.equal(fit(build(clip('a',.5,.5,'长'.repeat(70)))).blocked,1);
});
test('simultaneous titles avoid each other and consecutive titles can reuse the same position',()=>{
  const t=build(clip('a',.5,.05),clip('b',.5,.05));
  const moved=fit(t).commands;assert.equal(moved.length,2);
  assert.notDeepEqual(moved[0].clip.text_style,moved[1].clip.text_style);
  t.tracks[1].clips[0].start_frame=60;
  const reused=fit(t).commands;assert.deepEqual(reused[0].clip.text_style,reused[1].clip.text_style);
});
test('upper titles use full center while lower labels avoid reaction controls',()=>{
 const t=build(clip('top',480/1080,.18),clip('bottom',480/1080,.55));
 const r=fit(t);
 assert.equal(r.commands.length,1);
 assert.equal(r.commands[0].clip.text_style.position_x,.5);
 assert.equal(fit(build(r.commands[0].clip)).commands.length,0);
});
