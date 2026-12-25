import assert from 'node:assert/strict';
import test from 'node:test';
import fs from 'node:fs';

const panel = fs.readFileSync(new URL('../src/features/creative-copilot/panel.tsx', import.meta.url), 'utf8');
const css = fs.readFileSync(new URL('../src/features/creative-copilot/panel.css', import.meta.url), 'utf8');
const manifest = JSON.parse(fs.readFileSync(new URL('../../plugins/com.himind.media-workbench/media-workbench/plugin.json', import.meta.url), 'utf8'));

test('persistent plans restore from the creative-scoped plan list capability', () => {
  assert.match(panel, /media\.workbench\.copilot\.plan\.list/);
  assert.match(panel, /creative_id: context\.creative\.id/);
  assert.match(panel, /setPlans\(Array\.isArray\(payload\.plans\)/);
  assert.match(panel, /setJobs\(Array\.isArray\(payload\.jobs\)/);
  assert.match(panel, /\[context\?\.creative\.id, open, workspace\]/);
});

test('proposal, action plan, clarification and job cards are durable projections', () => {
  assert.match(panel, /data-card="proposal"/);
  assert.match(panel, /data-card="proposal_draft"/);
  assert.match(panel, /data-card="action_plan"/);
  assert.match(panel, /data-card="clarification"/);
  assert.match(panel, /data-card="job"/);
  assert.match(panel, /plan\.request === turn\.requestId/);
  assert.match(panel, /Proposal · 提案/);
  assert.match(panel, /Action Plan · 动作计划/);
  assert.match(panel, /Job · 后台任务/);
});

test('proposal staging is separate from explicit plan execution', () => {
  assert.match(panel, /media\.workbench\.conversation\.proposal\.stage/);
  assert.match(panel, /schema: turn\.proposal\.schema \|\| turn\.proposalSchema/);
  assert.match(panel, /action === 'apply' \? \{confirmed: true\} : \{\}/);
  assert.match(panel, /requestPlanAction\(plan, 'apply'\)/);
  assert.match(panel, /确认应用/);
  assert.match(panel, /确认撤销/);
  assert.doesNotMatch(panel, /session\.current\.send\([\s\S]{0,200}confirmed/);
});

test('project copilot context prefers the project source creative over a stale creative target', () => {
  const app = fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8');
  assert.match(app, /creativeOpen\s*\? creativeSelection\s*: sourceCreative/);
  assert.match(app, /const copilotScope = JSON\.stringify\(\[workspace, copilotContext\?\.creative\.id \?\? null\]\)/);
  assert.equal((app.match(/key=\{copilotScope\} drafts=\{copilotDrafts\.current\}/g) ?? []).length, 2);
  assert.match(app, /: sourceCreative \?\? \(detail \? null : targetedCreative \?\? creativeSelection\)/);
  assert.match(app, /setCreativeTargetId\(null\);\s+setCreativeSelection\(null\);/);
});
test('project copilot context uses the latest source creative revision when available', () => {
  const app = fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8');
  assert.match(app, /sourceSummary = detail\?\.project\.source_creative_id\s+\? creatives\.find/);
  assert.match(app, /revision: sourceSummary\?\.revision \|\| detail\.project\.source_creative_revision/);
  assert.match(app, /title: sourceSummary\?\.title \|\| detail\.project\.name/);
});
test('domain changes refresh the creative and project context after apply or undo', () => {
  assert.match(panel, /onDomainChanged\?\(\): Promise<void> \| void/);
  assert.match(panel, /payload\.state === 'applied' \|\| payload\.state === 'undone'.*onDomainChanged/);
  assert.match(fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8'), /loadCreatives\(workspace\); if \(selectedId\) await refreshDetail\(\)/);
});

test('blocked and stale results preserve the persistent plan and blockers', () => {
  assert.match(panel, /if \(payload\.plan\) upsertPlan\(payload\.plan\)/);
  assert.match(panel, /payload\.state === 'stale'/);
  assert.match(panel, /payload\.state === 'blocked'/);
  assert.match(panel, /payload\.blockers \|\| plan\.blockers/);
  assert.match(panel, /卡Blocker|cardBlockerLabel/);
});

test('job cards refresh and request cancellation through existing job capabilities', () => {
  assert.match(panel, /media\.workbench\.render\.status/);
  assert.match(panel, /media\.workbench\.render\.cancel/);
  assert.match(panel, /job\.stage === 'render' && active/);
  assert.match(panel, /确认取消/);
  assert.match(panel, /jobIsActive/);
});

test('proposal staging accepts both legacy goals and composite copilot targets', () => {
  const stage = manifest.capabilities.find((item) => item.id === 'media.workbench.conversation.proposal.stage');
  assert.equal(stage.input_schema.properties.target.properties.id.maxLength, 512);
  assert.equal(stage.input_schema.properties.target.properties.version.maxLength, 128);
  assert.ok(stage.input_schema.properties.target.properties.kind.enum.includes('media-workbench.copilot'));
  assert.ok(stage.input_schema.properties.schema.enum.includes('himind.media-workbench.copilot-proposal.v1'));
});

test('stage mappings expose creative drafts, review and render plans without fake undo', () => {
  assert.match(panel, /\['creative_goal', 'creative_sections', 'timeline_commands', 'creative_review', 'render_job'\]/);
  assert.match(panel, /\['creative_goal', 'creative_sections', 'timeline_commands'\]\.includes\(plan\.kind\)/);
  assert.match(panel, /plan\.kind === 'creative_review'\) return '确认运行复核'/);
  assert.match(panel, /plan\.kind === 'render_job'\) return '确认启动导出'/);
  assert.match(panel, /PLAN_IS_NOT_UNDOABLE: '该计划不支持撤销'/);
  assert.match(panel, /CANCEL_JOB_FROM_JOB_CARD: '请在 Job 卡取消任务'/);
});
test('card styling exposes states and the view declares every new capability', () => {
  assert.match(css, /\.creative-copilot-plan\[data-status='pending_confirmation'\]/);
  assert.match(css, /\.creative-copilot-job\[data-status='failed'\]/);
  assert.match(css, /\.creative-copilot-progress/);
  const external = new Set(manifest.contributes.views[0].external_capabilities);
  for (const id of [
    'media.workbench.conversation.proposal.stage',
    'media.workbench.copilot.plan.list',
    'media.workbench.copilot.plan.apply',
    'media.workbench.copilot.plan.undo',
    'media.workbench.copilot.plan.reject',
    'media.workbench.render.status',
    'media.workbench.render.cancel',
  ]) assert.ok(external.has(id), `${id} must be declared by the view`);
});

test('creative workstation entries open the persistent copilot and carry authored prompts into its composer', () => {
  const app = fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8');
  const creative = fs.readFileSync(new URL('../src/features/creative.tsx', import.meta.url), 'utf8');
  const briefPane = fs.readFileSync(new URL('../src/features/brief-pane.tsx', import.meta.url), 'utf8');
  const inspector = fs.readFileSync(new URL('../src/features/inspector.tsx', import.meta.url), 'utf8');
  assert.match(app, /const openCopilot = useCallback\(\(prompt\?: string\)/);
  assert.match(app, /setCopilotPrefill\(\{id: copilotPrefillSequence\.current, text: value\}\)/);
  assert.equal((app.match(/prefill=\{copilotPrefill\}/g) || []).length, 2);
  assert.match(app, /onPrefillHandled=\{handleCopilotPrefill\}/);
  assert.match(app, /onOpenCopilot=\{openCopilot\}/);
  assert.doesNotMatch(app, /show_main_window/);
  assert.match(creative, /onOpenCopilot\?\.\(prompt\.trim\(\) \|\| undefined\)/);
  assert.match(creative, /在副驾继续/);
  assert.doesNotMatch(creative, /show_main_window/);
  assert.match(briefPane, /打开创作副驾/);
  assert.match(briefPane, /onOpenCopilot/);
  assert.match(inspector, /onOpenCopilot\(`\$\{lines\.join\('\\n'\)\}/);
  assert.doesNotMatch(inspector, /show_main_window/);
  assert.match(panel, /draft\.trim\(\) \? draft \+ '\\n' \+ prefill\.text : prefill\.text/);
  assert.match(panel, /setDraft\(next\)/);
  assert.match(panel, /input\.setSelectionRange\(next\.length, next\.length\)/);
  assert.match(panel, /onPrefillHandled\?\.\(prefill\.id\)/);
});
test('an unsaved timeline is omitted from copilot context instead of becoming revision zero', () => {
  const app = fs.readFileSync(new URL('../src/app.tsx', import.meta.url), 'utf8');
  assert.match(app, /timelineSummary\?\.projectId === linkedProject\.id && timelineSummary\.revision !== undefined/);
  assert.match(app, /\? \{revision: timelineSummary\.revision, hasClips: timelineSummary\.hasClips\}/);
  assert.doesNotMatch(app, /timelineSummary\.revision \?\? 0/);
});
test('current sends let the backend canonicalize project and timeline versions before delivery', () => {
  assert.match(panel, /const resolveTarget = pinned \? target : \{\.\.\.target, version: ''\}/);
  assert.match(panel, /media\.workbench\.conversation\.context/);
  assert.match(panel, /session\.current\.resolve\(canonicalTarget\)/);
  assert.match(panel, /canonicalTarget\.id !== resolveTarget\.id/);
  assert.match(panel, /pinned targets keep their exact version/i);
});
test('persistent plan cards keep action details visible and collapse long proposal source text', () => {
  assert.match(panel, /data-plan-id=\{plan\.plan_id\}/);
  assert.match(panel, /className="creative-copilot-plan-head"/);
  assert.match(panel, /className="creative-copilot-impact-list"/);
  assert.match(panel, /<details className="creative-copilot-plan-source">/);
  assert.match(panel, /<summary>查看原始提案<\/summary>/);
  assert.match(css, /\.creative-copilot-plan-source p \{[^}]*max-height: 240px/s);
});

test('copilot visual rules use semantic tokens and maintain the readable type floor', () => {
  assert.match(css, /font-size: var\(--text-xs\)/);
  assert.doesNotMatch(css, /#[0-9a-fA-F]{3,8}/);
  assert.doesNotMatch(css, /rgba?\(/);
  assert.match(css, /background: var\(--surface-app\)/);
  assert.match(css, /border-left: 1px solid var\(--border-strong\)/);
});
test('proposal envelopes are unwrapped before display, staging and persisted-source rendering', () => {
  assert.match(panel, /function proposalText\(value: ProposalLike \| string \| undefined\): string/);
  assert.match(panel, /JSON\.parse\(text\).*proposal/s);
  assert.match(panel, /normalizeProposal\(result\?\.proposal\)/);
  assert.match(panel, /normalizeProposal\(result\.proposal\)/);
  assert.match(panel, /const sourceText = proposalText\(String\(plan\.source_text/);
});
