import assert from 'node:assert/strict';
import test from 'node:test';
import {projectStoryOverview} from '../src/utils/atelier-canvas-overview.ts';

const node = (id, ref_type, ref_id = id, metadata = {}) => ({id, ref_type, ref_id, metadata});

function storyFixture(beatCount, childrenPerBeat = 2) {
  const nodes = [];
  const edges = [];
  for (let beat = 0; beat < beatCount; beat += 1) {
    const beatID = `beat-${beat}`;
    nodes.push(node(beatID, 'script_beat', `b${beat}`, {title: `节拍 ${beat + 1}`}));
    if (beat > 0) edges.push({source_node_id: `beat-${beat - 1}`, target_node_id: beatID, relation: 'story_order'});
    for (let child = 0; child < childrenPerBeat; child += 1) {
      const shotID = `shot-${beat}-${child}`;
      nodes.push(node(shotID, 'shot', `s${beat}-${child}`));
      edges.push({source_node_id: beatID, target_node_id: shotID, relation: 'depicts'});
    }
  }
  return {nodes, edges};
}

test('empty canvas returns an empty stable projection', () => {
  const result = projectStoryOverview([], [], []);
  assert.equal(result.rects.size, 0);
  assert.equal(result.columns, 0);
  assert.deepEqual(result.groups, []);
});

test('script beats form story-ordered columns and descendants stay in their beat group', () => {
  const nodes = [
    node('beat-2', 'script_beat', 'b2'),
    node('shot-2', 'shot', 's2'),
    node('beat-1', 'script_beat', 'b1'),
    node('scene-1', 'scene', 'sc1'),
    node('shot-1', 'shot', 's1'),
    node('anchor-1', 'asset_anchor', 'a1'),
  ];
  const edges = [
    {source_node_id: 'beat-1', target_node_id: 'beat-2', relation: 'story_order'},
    {source_node_id: 'beat-1', target_node_id: 'shot-1', relation: 'depicts'},
    {source_node_id: 'beat-2', target_node_id: 'shot-2', relation: 'depicts'},
    {source_node_id: 'scene-1', target_node_id: 'shot-1', relation: 'contains'},
    {source_node_id: 'anchor-1', target_node_id: 'shot-1', relation: 'reference'},
  ];
  const result = projectStoryOverview(nodes, ['beat-1', 'beat-2'], edges, 0);
  assert.ok(result.rects.get('beat-1').x < result.rects.get('beat-2').x);
  assert.ok(result.rects.get('shot-1').y > result.rects.get('beat-1').y + 100);
  assert.ok(result.rects.get('scene-1').y > result.rects.get('beat-1').y + 100);
  assert.ok(result.rects.get('anchor-1').y >= result.rects.get('shot-1').y);
  assert.ok(result.rects.get('shot-2').y > result.rects.get('shot-1').y);
});

test('projection retains every supplied object and never mutates inputs', () => {
  const {nodes, edges} = storyFixture(7, 4);
  nodes.push(node('note', 'note'));
  nodes.push(node('source', 'source_manifest'));
  edges.push({source_node_id: 'source', target_node_id: 'shot-0-0', relation: 'source_for'});
  const frozen = JSON.parse(JSON.stringify(nodes));
  const result = projectStoryOverview(nodes, nodes.filter((item) => item.ref_type === 'script_beat').map((item) => item.id), edges);
  assert.equal(result.rects.size, nodes.length);
  assert.equal(result.groups.filter((group) => !group.beatID.endsWith('::lane') && group.beatID !== 'loose::other').length, 7);
  assert.deepEqual(nodes, frozen);
});

test('overview gives every object a readable card and a bounded beat grid', () => {
  for (const beats of [7, 11, 20]) {
    const {nodes, edges} = storyFixture(beats, 2);
    const result = projectStoryOverview(nodes, nodes.filter((item) => item.ref_type === 'script_beat').map((item) => item.id), edges);
    assert.equal(result.rects.size, nodes.length, `beats=${beats}`);
    assert.equal(result.groups.filter((group) => !group.beatID.endsWith('::lane') && group.beatID !== 'loose::other').length, beats, `beats=${beats}`);
    assert.ok(result.columns <= (beats <= 8 ? 3 : beats <= 16 ? 4 : 5), `beats=${beats}`);
    for (const rect of result.rects.values()) {
      assert.ok(rect.width >= 140, `beats=${beats} width=${rect.width}`);
      assert.ok(rect.height >= 80, `beats=${beats} height=${rect.height}`);
    }
  }
});

test('support cards use a separate compact column instead of stretching the story row', () => {
  const nodes = [
    node('beat', 'script_beat', 'b', {title: '开场'}),
    node('shot', 'shot'),
    node('anchor', 'asset_anchor'),
    node('note', 'note'),
  ];
  const edges = [
    {source_node_id: 'beat', target_node_id: 'shot', relation: 'depicts'},
    {source_node_id: 'anchor', target_node_id: 'shot', relation: 'reference'},
    {source_node_id: 'note', target_node_id: 'beat', relation: 'related'},
  ];
  const result = projectStoryOverview(nodes, ['beat'], edges, 0);
  assert.ok(result.rects.get('shot').y > result.rects.get('beat').y + 100);
  assert.ok(result.rects.get('anchor').y > result.rects.get('shot').y);
  assert.ok(result.rects.get('note').y >= result.rects.get('shot').y);
  assert.ok(result.groups[0].width >= result.rects.get('beat').width);
});

test('active beat expands into a readable shot lane while the rest stay on the story rail', () => {
  const {nodes, edges} = storyFixture(12, 2);
  const beatIDs = nodes.filter((item) => item.ref_type === 'script_beat').map((item) => item.id);
  const result = projectStoryOverview(nodes, beatIDs, edges, 3);
  assert.equal(result.groups.filter((group) => group.state === 'active').length, 2);
  assert.ok(result.groups.some((group) => group.title.includes('第 4 拍') && group.title.includes('镜头')));
  assert.equal(result.groups.filter((group) => group.state === 'collapsed' && !group.beatID.endsWith('::lane') && group.beatID !== 'loose::other').length, 11);
  assert.ok(result.rects.get('shot-3-0').y > result.rects.get('beat-3').y + 100);
  assert.ok(result.rects.get('shot-0-0').y > result.rects.get('shot-3-0').y);
  assert.ok(result.rects.get('beat-0').width >= 220);
  assert.ok(result.rects.get('shot-3-0').width >= 280);
});

test('unbound objects are labeled as other content instead of masquerading as the active shot lane', () => {
  const {nodes, edges} = storyFixture(12, 2);
  nodes.push(node('loose-scene', 'scene'));
  nodes.push(node('loose-shot', 'shot'));
  const beatIDs = nodes.filter((item) => item.ref_type === 'script_beat').map((item) => item.id);
  const result = projectStoryOverview(nodes, beatIDs, edges, 0);
  const other = result.groups.find((group) => group.beatID === 'loose::other');
  assert.ok(other);
  assert.match(other.title, /其他内容/);
  assert.match(other.title, /2 项/);
  assert.equal(other.state, 'collapsed');
});

test('global overview keeps all rects reachable while only showing the story rail, active lane, and true unbound content', () => {
  const {nodes, edges} = storyFixture(12, 2);
  nodes.push(node('loose-scene', 'scene'));
  nodes.push(node('loose-shot', 'shot'));
  const beatIDs = nodes.filter((item) => item.ref_type === 'script_beat').map((item) => item.id);
  const result = projectStoryOverview(nodes, beatIDs, edges, 0);
  assert.equal(result.rects.size, nodes.length);
  assert.equal(result.visibleNodeIDs.size, 14);
  assert.ok(result.visibleNodeIDs.has('beat-0'));
  assert.ok(result.visibleNodeIDs.has('shot-0-0'));
  assert.ok(!result.visibleNodeIDs.has('loose-scene'));
  assert.ok(!result.visibleNodeIDs.has('loose-shot'));
  assert.ok(!result.visibleNodeIDs.has('shot-1-0'));
});

test('every beat stays reachable when only the active beat has expanded shots', () => {
  const {nodes, edges} = storyFixture(20, 2);
  const beatIDs = nodes.filter((item) => item.ref_type === 'script_beat').map((item) => item.id);
  const result = projectStoryOverview(nodes, beatIDs, edges, 0);
  assert.equal(result.groups.filter((group) => !group.beatID.endsWith('::lane') && group.beatID !== 'loose::other').length, 20);
  assert.equal(result.rects.size, nodes.length);
  assert.equal(result.columns, 5);
  assert.ok(result.rects.get('beat-19').y > result.rects.get('beat-0').y);
});
test('200-node story canvas remains fully projected without losing node identity or geometry', () => {
  const {nodes, edges} = storyFixture(40, 4);
  assert.equal(nodes.length, 200);
  const beatIDs = nodes.filter((item) => item.ref_type === 'script_beat').map((item) => item.id);
  const started = performance.now();
  const result = projectStoryOverview(nodes, beatIDs, edges, 0);
  const elapsed = performance.now() - started;
  assert.equal(result.rects.size, 200);
  assert.equal(new Set(nodes.map((item) => item.id)).size, 200);
  for (const item of nodes) {
    const rect = result.rects.get(item.id);
    assert.ok(rect, `missing rect for ${item.id}`);
    assert.ok(Number.isFinite(rect.x) && Number.isFinite(rect.y));
    assert.ok(rect.width >= 140 && rect.height >= 44);
  }
  assert.ok(elapsed < 250, `200-node projection took ${elapsed.toFixed(1)}ms`);
});