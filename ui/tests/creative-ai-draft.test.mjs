import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
const preview = fs.readFileSync(new URL('../src/features/creative-draft-preview.tsx', import.meta.url), 'utf8');
const bar = fs.readFileSync(new URL('../src/features/ai-creation-bar.tsx', import.meta.url), 'utf8');
const styles = fs.readFileSync(new URL('../src/styles.css', import.meta.url), 'utf8');

test('short-drama workspace exposes the shared AI draft path', () => {
  assert.match(creative, /<AiCreationBar/);
  assert.match(creative, /mode=\{isCodeCreative \? 'code_animation' : 'drama'\}/);
  assert.match(creative, /media\.workbench\.creative\.ai-draft\.plan/);
  assert.match(creative, /media\.workbench\.creative\.ai-draft\.apply/);
  assert.match(creative, /media\.workbench\.creative\.ai-draft\.undo/);
  assert.match(creative, /confirmed: true/);
  assert.match(creative, /<CreativeDraftPreview plan=\{aiDraftPlan\}/);
});

test('short-drama AI drafts use contextual section regeneration', () => {
  assert.match(creative, /crossViewSelection\.type === 'shot' \? 'storyboard'/);
  assert.match(creative, /activeTab === 'characters'\) section = 'characters'/);
  assert.match(creative, /activeTab === 'script' \|\| activeTab === 'review'\) section = 'script'/);
  assert.match(creative, /target_ref: target\.targetRef/);
});

test('creative draft preview separates human review from application', () => {
  assert.match(preview, /计划|草稿/);
  assert.match(preview, /AI 短剧草稿/);
  assert.match(preview, /应用后生成新的创作稿 revision/);
  assert.match(preview, /应用草稿/);
  assert.match(preview, /查看结构化数据/);
  assert.match(bar, /已应用，可撤销/);
  assert.match(styles, /\.creative-draft-preview-sections/);
  assert.match(styles, /@media \(max-width: 760px\)/);
});
test('code animation uses the same review protocol with controlled templates', () => {
  assert.match(creative, /isCodeCreative/);
  assert.match(creative, /media\.workbench\.creative\.code-plan/);
  assert.match(creative, /mode=\{isCodeCreative \? 'code_animation' : 'drama'\}/);
  assert.match(preview, /代码动画制作/);
  assert.match(preview, /CodeProductionBody/);
  assert.match(preview, /render\.mjs/);
  assert.match(styles, /\.creative-code-parameters/);
});
test('creative draft preview owns Escape and restores focus without closing the workspace', () => {
  assert.match(preview, /event\.preventDefault\(\);\s*event\.stopPropagation\(\);/);
  assert.match(preview, /document\.addEventListener\('keydown', onKeyDown\)/);
  assert.match(preview, /document\.removeEventListener\('keydown', onKeyDown\)/);
  assert.match(preview, /event\.key !== 'Tab'/);
  assert.match(preview, /data-ai-plan-preview-trigger/);
  assert.match(preview, /previousFocus && previousFocus !== document\.body/);
  assert.match(preview, /closeButtonRef\.current\?\.focus\(\)/);
});
test('AI draft apply and undo refresh the current creative detail', () => {
  assert.equal((creative.match(/await select\(detail\.id\);/g) || []).length, 2);
  assert.doesNotMatch(creative, /await load\(detail\.id\);/);
});