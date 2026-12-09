import test from 'node:test';
import assert from 'node:assert/strict';
import {audibleAudioTracks, isMusicTrack, narrationWindows} from '../src/features/timeline/audio-audibility.ts';

test('program audible set matches renderer Solo-overrides-Mute semantics for every two-track state',()=>{
  for(let bits=0;bits<16;bits++) {
    const a={id:'A',kind:'audio',muted:Boolean(bits&1),solo:Boolean(bits&2)};
    const b={id:'B',kind:'audio',muted:Boolean(bits&4),solo:Boolean(bits&8)};
    const video={id:'V',kind:'video',solo:true},before=structuredClone([a,b,video]);
    const anySolo=a.solo||b.solo;
    const expected=[a,b].filter(track=>anySolo?track.solo:!track.muted).map(track=>track.id);
    assert.deepEqual(audibleAudioTracks([a,b,video]).map(track=>track.id),expected,`state ${bits}`);
    assert.deepEqual([a,b,video],before);
  }
});

test('muted Solo remains audible and suppresses non-solo audio; multiple solos mix together',()=>{
  const a={id:'A',kind:'audio',solo:true,muted:true},b={id:'B',kind:'audio'},c={id:'C',kind:'audio',solo:true};
  assert.deepEqual(audibleAudioTracks([a,b,c]),[a,c]);
  assert.deepEqual(audibleAudioTracks([{kind:'video',solo:true},b]),[b]);
  assert.deepEqual(audibleAudioTracks([]),[]);
});

test('ducking windows use audible narration roles and rational sequence time', () => {
  const clip = {id: 'first', start_frame: 24000, duration_frames: 12000};
  const narration = {kind: 'audio', role: 'narration', clips: [clip]};
  const music = {kind: 'audio', role: 'bgm', clips: []};
  const ambience = {kind: 'audio', role: 'ambience', clips: [clip]};
  const tracks = [narration, music, ambience, {...narration, role: 'voice', muted: true}];
  const fps = 24000 / 1001;
  const expected = [{start: clip.start_frame / fps, end: (clip.start_frame + clip.duration_frames) / fps}];
  assert.deepEqual(narrationWindows(audibleAudioTracks(tracks), fps), expected);
  assert.deepEqual(narrationWindows(audibleAudioTracks(tracks), fps, clip.id), []);
  assert.deepEqual(narrationWindows(audibleAudioTracks([narration, {...music, solo: true}]), fps), []);
  assert.deepEqual(narrationWindows(audibleAudioTracks([{...narration, role: 'voice', muted: true, solo: true}, {...music, solo: true}]), fps), expected);
  assert.deepEqual(tracks.filter(isMusicTrack), [music]);
});
