import test from 'node:test';
import assert from 'node:assert/strict';
import {shotTakeMedia, shotTakeVersionLabel} from '../src/utils/shot-take-media.ts';

test('declared audio without extension remains an audio preview', () => {
  assert.deepEqual(shotTakeMedia({kind: 'audio', path: 'artifact:voice'}), {kind: 'audio', label: '音频', mimeType: 'audio/wav'});
});
test('historical takes infer media from local paths and ignore URL suffixes', () => {
  assert.equal(shotTakeMedia({path: 'C:\\素材\\FRAME.JPG?revision=2'}).kind, 'image');
  assert.equal(shotTakeMedia({generation_manifest: {path: '/audio/voice.M4A'}}).mimeType, 'audio/mp4');
  assert.equal(shotTakeMedia({path: 'clip.webm'}).mimeType, 'video/webm');
});
test('unknown files do not invent a video result', () => {
  assert.equal(shotTakeMedia({kind: 'document', path: 'notes.txt'}).kind, 'file');
  assert.equal(shotTakeMedia(null).label, '素材');
});
test('mixed take kinds use a neutral version heading', () => {
  assert.equal(shotTakeVersionLabel([{kind: 'image'}, {kind: 'audio'}]), '素材版本');
  assert.equal(shotTakeVersionLabel([{path: 'voice.wav'}]), '音频版本');
  assert.equal(shotTakeVersionLabel([{path: 'frame.png'}]), '图片版本');
});
