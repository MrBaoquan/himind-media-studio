import assert from 'node:assert/strict';
import test from 'node:test';
import {parseConfirmedCoverCopy} from '../src/features/cover-copy.ts';

const confirmed = JSON.stringify({
  schema_version: 1,
  selected_candidate: 'B',
  signature: {cn: '皖美拾光', en: 'LIGHT, GATHERED IN ANHUI'},
  cover_copy: {
    main: '皖北的春天，藏在麦田里',
    sub: '风吹麦浪，也吹醒了故乡',
    main_lines: ['皖北的春天', '藏在麦田里'],
    sub_lines: ['风吹麦浪，也吹醒了故乡'],
    layout_hint: 'normal',
  },
});

test('confirmed cover-copy JSON maps to editable draft fields', () => {
  assert.deepEqual(parseConfirmedCoverCopy(confirmed), {
    candidate: 'B',
    title: '皖北的春天，藏在麦田里',
    detail: '风吹麦浪，也吹醒了故乡',
  });
});

test('confirmed cover-copy JSON accepts independent branding and rejects unconfirmed candidates', () => {
  assert.throws(() => parseConfirmedCoverCopy('{'), /无法解析/);
  assert.equal(parseConfirmedCoverCopy(confirmed.replace('皖美拾光', '艺路繁华')).candidate, 'B');
  assert.throws(() => parseConfirmedCoverCopy(confirmed.replace('"B"', '"G"')), /候选编号/);
});
