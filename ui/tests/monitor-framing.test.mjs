import test from 'node:test';
import assert from 'node:assert/strict';
import {monitorObjectPosition, monitorPrimaryTransform, monitorOverlayGeometry, monitorClipScale, monitorOverlayTransform} from '../src/features/timeline/monitor-framing.ts';

test('main-picture transform uses centered scale and clockwise rotation, keeping legacy default', () => {
  assert.equal(monitorPrimaryTransform(),'scale(1) rotate(0deg)');
  assert.equal(monitorPrimaryTransform({scale:0}),'scale(1) rotate(0deg)');
  assert.equal(monitorPrimaryTransform({scale:.5,rotation:450}),'scale(0.5) rotate(90deg)');
});

test('inspector unspecified scale follows distinct main and upper-picture renderer defaults', () => {
  assert.equal(monitorClipScale(undefined, true),1);
  assert.equal(monitorClipScale(undefined, false),.35);
  assert.equal(monitorClipScale({scale:0}, false),.35);
  assert.equal(monitorClipScale({scale:1}, false),1);
});

test('upper picture rotates clockwise about its positioned center without scaling its rotated bounds', () => {
  assert.equal(monitorOverlayTransform(), 'translate(-50%, -50%) rotate(0deg)');
  assert.equal(monitorOverlayTransform({rotation:450}), 'translate(-50%, -50%) rotate(90deg)');
  assert.equal(monitorOverlayTransform({rotation:-45,scale:2}), 'translate(-50%, -50%) rotate(-45deg)');
});

test('landscape source in portrait output keeps exporter center and clamps edge crops', () => {
  const source = {width:1920,height:1080}, canvas={width:1080,height:1920};
  assert.equal(monitorObjectPosition(source,canvas),'50% 50%');
  assert.equal(monitorObjectPosition(source,canvas,1,1),'100% 50%');
  assert.equal(monitorObjectPosition(source,canvas,-1,-1),'0% 50%');
  const [x] = monitorObjectPosition(source,canvas,0.12).split('%').map(Number);
  // Export scales to 3413.33px, then crops at 1166.67 + .12*3413.33.
  assert.ok(Math.abs(x - (1166.6666667+409.6)/2333.3333333*100)<0.00001);
});
test('portrait source in landscape output offsets vertical crop only', () => {
  assert.equal(monitorObjectPosition({width:1080,height:1920},{width:1920,height:1080},0,1),'50% 100%');
  assert.equal(monitorObjectPosition({width:0,height:0},{width:1920,height:1080}),'50% 50%');
});

test('overlay geometry preserves original-source scale and exporter even pixel dimensions', () => {
  assert.deepEqual(monitorOverlayGeometry({width:160,height:90},{width:160,height:90},{scale:.5,position_x:.25,position_y:-.25}),{width:'50%',height:`${46/90*100}%`,left:'75%',top:'25%'});
  const geometry=monitorOverlayGeometry({width:1920,height:1080},{width:1080,height:1920},{scale:.35});
  assert.equal(geometry.width,`${672/1080*100}%`);
  assert.equal(geometry.height,`${378/1920*100}%`);
  assert.equal(monitorOverlayGeometry({width:160,height:90},{width:160,height:90},{scale:0}).width,'35%');
});
