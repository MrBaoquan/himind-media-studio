import test from 'node:test';
import assert from 'node:assert/strict';
import {parseCube, applyCube} from '../src/features/timeline/lut-thumbnail.ts';

function cube(transform = (r,g,b) => [r,g,b]) {
  const rows = [];
  for (let b=0;b<2;b++) for (let g=0;g<2;g++) for (let r=0;r<2;r++) rows.push(transform(r,g,b).join(' '));
  return parseCube(['TITLE "test"','LUT_3D_SIZE 2','DOMAIN_MIN 0 0 0','DOMAIN_MAX 1 1 1',...rows].join('\n'));
}
test('CUBE thumbnail preserves identity, alpha and axis order at endpoints and interpolated values', () => {
  const source = new Uint8ClampedArray([0,255,0,255,41,82,129,170,255,0,255,255]);
  assert.deepEqual(applyCube(source,cube()),source);
  assert.deepEqual([...applyCube(new Uint8ClampedArray([40,80,120,255]),cube((r,g,b)=>[b,r,g]))],[120,40,80,255]);
  assert.deepEqual([...source],[0,255,0,255,41,82,129,170,255,0,255,255]);
});
test('malformed grids and reversed domains cannot produce misleading previews', () => {
  assert.throws(()=>parseCube('LUT_3D_SIZE 2\n0 0 0'));
  assert.throws(()=>parseCube('LUT_3D_SIZE 2\nDOMAIN_MAX 0 0 0'));
  assert.throws(()=>parseCube('LUT_1D_SIZE 2\n0 0 0\n1 1 1'));
});
