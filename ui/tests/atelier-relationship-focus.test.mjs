import assert from 'node:assert/strict';
import test from 'node:test';
import {relationshipFocus} from '../src/utils/atelier-relationship-focus.ts';

test('no selection has no relationship emphasis', () => {
  assert.deepEqual(relationshipFocus([], [{id:'e1',source_node_id:'a',target_node_id:'b'}]), {active:false,nodeIDs:new Set(),edgeIDs:new Set()});
});
test('selection keeps direct neighbors while unrelated nodes are filtered from focus', () => {
  const result=relationshipFocus(['b'],[{id:'e1',source_node_id:'a',target_node_id:'b'},{id:'e2',source_node_id:'c',target_node_id:'d'}]);
  assert.equal(result.active,true);
  assert.deepEqual([...result.nodeIDs].sort(),['a','b']);
  assert.deepEqual([...result.edgeIDs],['e1']);
});
test('multi-selection combines direct edges and preserves selected nodes', () => {
  const result=relationshipFocus(['b','c'],[{id:'e1',source_node_id:'a',target_node_id:'b'},{id:'e2',source_node_id:'c',target_node_id:'d'}]);
  assert.deepEqual([...result.nodeIDs].sort(),['a','b','c','d']);
  assert.deepEqual([...result.edgeIDs].sort(),['e1','e2']);
});
