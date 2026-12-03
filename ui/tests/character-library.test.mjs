import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';
import {
  CHARACTER_REQUIRED_VIEWS,
  characterAssignedToCreative,
  characterCoverageCopy,
  characterReferenceAssets,
  characterUsageSummary,
  characterViewSlots,
} from '../src/utils/character-library.ts';

test('role references include character and location images while excluding video and sound', () => {
  const creative = {
    characters: {items: [{id: 'hero', name: '林澈'}]},
    scenes: {items: [{id: 'room', location: '控制室'}]},
    assets: {items: [
      {id: 'portrait', type: 'character_ref', character_id: 'hero', path: 'assets/hero.png'},
      {id: 'location', type: 'location_ref', scene_id: 'room', character_id: 'hero', path: 'assets/room.png'},
      {id: 'image', type: 'image', name: '服装参考', path: 'assets/coat.png'},
      {id: 'video', type: 'video', path: 'assets/take.mp4'},
      {id: 'voice', type: 'voice', path: 'assets/voice.wav'},
    ]},
  };
  assert.deepEqual(characterReferenceAssets(creative), [
    {id: 'portrait', path: 'assets/hero.png', label: '角色 · 林澈'},
    {id: 'location', path: 'assets/room.png', label: '场景 · 控制室'},
    {id: 'image', path: 'assets/coat.png', label: '服装参考'},
  ]);
});

test('reference fallback keeps original identifiers and paths while showing only a file name', () => {
  const path = 'C:\\project\\assets\\reference.png';
  assert.deepEqual(characterReferenceAssets({assets: {items: [{type: 'image', path}]}}), [
    {id: path, path, label: 'reference.png'},
  ]);
});

const complete = {
  id: 'char-lin', continuity_key: 'char-lin',
  coverage: {state: 'consistent', percent: 100, missing_views: []},
  views: CHARACTER_REQUIRED_VIEWS.map((view) => ({view, path: `assets/${view}.png`, status: 'approved'})),
  usage: {series_count: 1, episode_count: 2, creative_count: 2, shot_count: 8},
};

test('character library exposes ordered standard view slots', () => {
  const slots = characterViewSlots(complete);
  assert.deepEqual(slots.map((slot) => slot.view), [...CHARACTER_REQUIRED_VIEWS]);
  assert.equal(slots[0].label, '正面');
  assert.equal(slots[0].image.status, 'approved');
});

test('character coverage distinguishes complete, review and missing views', () => {
  assert.equal(characterCoverageCopy(complete).label, '视图集完整');
  assert.equal(characterCoverageCopy({coverage: {state: 'needs_review', percent: 75, missing_views: []}}).tone, 'warn');
  const missing = characterCoverageCopy({coverage: {state: 'incomplete', percent: 25, missing_views: ['side', 'back']}});
  assert.equal(missing.tone, 'error');
  assert.match(missing.label, /缺 2 视图/);
});

test('character usage and creative assignment are traceable', () => {
  assert.equal(characterUsageSummary(complete).label, '1 系列 · 2 集 · 2 份创作稿 · 8 镜头');
  assert.equal(characterAssignedToCreative(complete, {characters: {items: [{id: 'char-lin'}]}}), true);
  assert.equal(characterAssignedToCreative(complete, {characters: {items: [{library_character_id: 'char-lin'}]}}), true);
  assert.equal(characterAssignedToCreative(complete, {characters: {items: []}}), false);
});

test('creative characters tab is a visual character library rather than a flat form', () => {
  const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
  const library = fs.readFileSync(new URL('../src/features/character-library.tsx', import.meta.url), 'utf8');
  assert.match(creative, /label: '角色库'/);
  assert.match(creative, /<CharacterLibraryPanel/);
  assert.match(library, /data-testid="character-library"/);
  assert.equal((library.match(/aria-label="返回画布"/g) || []).length, 1);
  assert.match(library, /data-testid="character-view-grid"/);
  assert.match(library, /data-testid="voice-sample-list"/);
  assert.match(library, /media\.workbench\.character\.library\.import/);
  assert.match(library, /data-testid="character-ai-studio"/);
  assert.match(library, /data-testid="character-director-mode"/);
  assert.match(library, /wardrobe_variant/);
  assert.match(library, /data-testid="character-wardrobe-gallery"/);
  assert.match(library, /当前标准视图/);
  assert.match(library, /media\.workbench\.character\.voice\.generate/);
  assert.match(library, /media\.workbench\.character\.voice\.bind/);
  assert.match(library, /data-testid="character-voice-entry"/);
  assert.match(library, /data-testid="character-voice-draft"/);
  assert.match(library, /allow_restricted_voice/);
  assert.match(library, /正式商用前仍需替换/);
  assert.match(library, /不可商用/);
  assert.match(library, /data-testid="character-advanced-inspector"/);
  assert.match(library, /media\.workbench\.character\.plan/);
  assert.match(library, /media\.workbench\.character\.generate/);
  assert.match(library, /media\.workbench\.character\.view\.regenerate/);
  assert.match(library, /media\.workbench\.character\.generation\.accept/);
  assert.match(library, /media\.workbench\.character\.generation\.qa/);
  assert.match(library, /data-testid="character-generation-refresh-qa"/);
  assert.match(library, /media\.workbench\.character\.library\.sync/);
  assert.match(creative, /data-testid="identity-visual-evidence"/);
  assert.match(creative, /<CharacterImage/);
});
