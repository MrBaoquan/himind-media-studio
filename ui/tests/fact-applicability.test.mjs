import test from 'node:test';
import assert from 'node:assert/strict';
import {factCoverage} from '../src/utils/atelier-review-model.ts';

test('fictional dialogue without claims does not generate missing factual evidence', () => {
  const view = factCoverage({brief:{creative_path:'drama'},script:{beats:[{id:'b1',narration:'虚构对白'}]}});
  assert.equal(view.applicable, false);
  assert.equal(view.unlinkedBeats, 0);
  assert.equal(view.rows[0].required, false);
});
test('explainer and explicitly factual drama beats retain evidence checks', () => {
  assert.equal(factCoverage({brief:{creative_path:'explainer'},script:{beats:[{id:'b1'}]}}).unlinkedBeats, 1);
  const view = factCoverage({brief:{creative_path:'drama'},script:{beats:[{id:'b1',requires_fact_check:true},{id:'b2',claim_refs:['missing']},{id:'b3'}]}});
  assert.equal(view.applicable, true);
  assert.equal(view.unlinkedBeats, 1);
  assert.equal(view.missingClaimRefs, 1);
  assert.equal(view.requiredRows.length, 2);
});

test('legacy scene objects identify fictional dialogue while explicit claims still need evidence', () => {
  const draft = {scenes:{items:[{character_ids:['hero']}]},research:{claims:[{id:'c1'}]},script:{beats:[{id:'fiction'},{id:'quoted',claim_ids:['c1']},{id:'broken',claim_refs:['missing']}]}};
  const view = factCoverage(draft);
  assert.deepEqual(view.rows.map(row => row.required), [false, true, true]);
  assert.equal(view.unlinkedBeats, 0);
  assert.equal(view.missingClaimRefs, 1);
  assert.deepEqual(view.requiredRows.map(row => row.beatId), ['quoted','broken']);
  assert.equal(factCoverage({...draft,brief:{fact_check_required:true}}).unlinkedBeats, 1);
});
