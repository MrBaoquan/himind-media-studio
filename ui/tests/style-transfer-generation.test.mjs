import assert from 'node:assert/strict';
import test from 'node:test';
import {
  failedOutputStyleAudit,
  prepareOutputStyleAudit,
  presentOutputStyleAudit,
  projectOutputStyleAudit,
  resolveStyleGenerationReference,
  validateOutputStyleAuditDocument,
  validateOutputStyleAuditProfile,
} from '../src/utils/style-transfer-generation.ts';

const manifestHash = 'a'.repeat(64);
const sourceVideoHash = 'b'.repeat(64);

function linkedSource(overrides = {}) {
  return {
    source_manifest_ref: 'src-style-test',
    manifest_sha256: manifestHash,
    integrity: {state: 'verified', sha256: sourceVideoHash},
    manifest: {
      reference: {
        style_transfer_declaration: {
          commercial_use: true,
          reference_rights_confirmed: true,
          risk_items_reviewed: true,
          has_brand_assets: false,
          has_people: false,
          has_third_party_music: false,
        },
      },
    },
    style_transfer: {
      style_profile_id: 'style-source-test',
      originality_report_id: 'audit-reference-old',
      profile_record_state: 'ready',
      profile: {
        state: 'ready',
        source_hash_match: 'match',
        artifact_path: '.himind-media/style-profiles/style-source-test/style-profile.json',
        record: {
          schema: 'himind.style-profile.v1',
          id: 'style-source-test',
          analyzer_version: 'style-profile-v1',
          created_at: '2026-10-29T00:00:00Z',
          source: {sha256: sourceVideoHash},
          visual: {luminance_key: 'low-key', saturation_level: 'muted'},
          dimensions: [
            {dimension: 'visual.luminance_contrast', transferable: true, rule: '保持低调光和柔和明暗层次'},
            {dimension: 'visual.palette', transferable: true, rule: '使用克制的主色关系'},
            {dimension: 'editing.cut_rhythm', transferable: false, rule: '沿用参考片的切点节奏'},
          ],
        },
      },
    },
    ...overrides,
  };
}

test('applies transferable visual rules and records exact source/profile lineage', async () => {
  const result = await resolveStyleGenerationReference(linkedSource());

  assert.equal(result.state, 'ready');
  assert.match(result.prompt_suffix, /保持低调光和柔和明暗层次/);
  assert.doesNotMatch(result.prompt_suffix, /沿用参考片的切点节奏/);
  assert.match(result.prompt_suffix, /不要复刻参考视频/);
  assert.equal(result.lineage.style_profile_id, 'style-source-test');
  assert.equal(result.lineage.source_manifest_sha256, manifestHash);
  assert.equal(result.lineage.source_video_sha256, sourceVideoHash);
  assert.equal(result.lineage.reference_style_audit_id, 'audit-reference-old');
  assert.match(result.lineage.style_profile_fingerprint, /^[a-f0-9]{64}$/);
});

test('changes the request fingerprint when the source manifest version changes', async () => {
  const first = await resolveStyleGenerationReference(linkedSource());
  const second = await resolveStyleGenerationReference(linkedSource({manifest_sha256: 'c'.repeat(64)}));

  assert.equal(first.state, 'ready');
  assert.equal(second.state, 'ready');
  assert.notEqual(first.fingerprint, second.fingerprint);
});

test('changes the request fingerprint and detects profile version drift', async () => {
  const source = linkedSource();
  const first = await resolveStyleGenerationReference(source);
  source.style_transfer.profile.record.analyzer_version = 'style-profile-v2';
  const changed = await resolveStyleGenerationReference(source);

  assert.notEqual(first.fingerprint, changed.fingerprint);
  const preparation = prepareOutputStyleAudit(first.lineage, 'C:/workspace', 'media/shot.mp4');
  assert.equal(preparation.state, 'ready');
  assert.equal((await validateOutputStyleAuditProfile(preparation, source.style_transfer.profile.record)).state, 'blocked');
});

test('stores an output audit separately from the source audit and validates its target', async () => {
  const lineage = (await resolveStyleGenerationReference(linkedSource())).lineage;
  const preparation = prepareOutputStyleAudit(lineage, 'C:/workspace', 'media\\shot.mp4');
  assert.equal(preparation.state, 'ready');
  assert.equal(preparation.request.video_path, 'media/shot.mp4');
  assert.equal((await validateOutputStyleAuditProfile(preparation, linkedSource().style_transfer.profile.record)).state, 'ready');

  const output = projectOutputStyleAudit(preparation, {report_path: '.himind-media/style-audits/output/report.json', report: {
    id: 'audit-output-new',
    reference_profile_id: 'style-source-test',
    target_profile_id: 'style-target-test',
    target_video_path: 'media/shot.mp4',
    target_profile_path: '.himind-media/style-audits/output/target.json',
    decision: 'needs_review',
    manual_review_required: true,
  }});
  assert.equal(lineage.reference_style_audit_id, 'audit-reference-old');
  assert.equal(output.output_style_audit_id, 'audit-output-new');
  assert.equal(output.output_style_audit_path, '.himind-media/style-audits/output/report.json');
  assert.equal(output.output_style_audit_decision, 'needs_review');
  assert.equal(output.output_style_audit_review_state, 'required');
  assert.equal(output.output_style_audit_target_video_path, 'media/shot.mp4');
  assert.throws(() => projectOutputStyleAudit(preparation, {report_path: 'report.json', report: {
    id: 'audit-wrong-target', reference_profile_id: 'style-source-test', target_video_path: 'media/other.mp4', decision: 'approved',
  }}), /不匹配/);
});

test('records an unavailable output audit for later review without losing the video path', () => {
  const failure = failedOutputStyleAudit('media/shot.mp4', 'profile file changed');
  assert.equal(failure.output_style_audit_state, 'failed');
  assert.equal(failure.output_style_audit_review_state, 'pending');
  assert.equal(failure.output_style_audit_target_video_path, 'media/shot.mp4');
  assert.equal(failure.output_style_audit_error, 'profile file changed');
});

test('presents output audit states separately from the reference profile', () => {
  assert.deepEqual(presentOutputStyleAudit({style_transfer_reference: {style_profile_id: 'profile-a'}, output_style_audit_state: 'pending'}), {
    state: 'pending', decision: '', review_state: 'pending', label: '等待审计', tone: 'muted', report_id: '', report_path: '', target_video_path: '', error: '',
  });
  assert.equal(presentOutputStyleAudit({style_transfer_reference: {style_profile_id: 'profile-a'}, output_style_audit_state: 'completed', output_style_audit_decision: 'approved'}).label, '通过');
  assert.equal(presentOutputStyleAudit({style_transfer_reference: {style_profile_id: 'profile-a'}, output_style_audit_state: 'completed', output_style_audit_decision: 'needs_review'}).label, '待复核');
  assert.equal(presentOutputStyleAudit({style_transfer_reference: {style_profile_id: 'profile-a'}, output_style_audit_state: 'completed', output_style_audit_decision: 'blocked'}).label, '需要修改');
  assert.equal(presentOutputStyleAudit({style_transfer_reference: {style_profile_id: 'profile-a'}, output_style_audit_state: 'failed', output_style_audit_error: '报告读取失败'}).label, '审计失败');
  assert.equal(presentOutputStyleAudit({}).state, 'none');
});

test('only opens the audit report that matches its stored id and target video', () => {
  const view = presentOutputStyleAudit({output_style_audit_state: 'completed', output_style_audit_decision: 'approved', output_style_audit_id: 'audit-1', output_style_audit_path: 'reports/audit.json', output_style_audit_target_video_path: 'media/shot.mp4'});
  assert.equal(validateOutputStyleAuditDocument(view, {id: 'audit-1', target_video_path: 'media\\shot.mp4'}).id, 'audit-1');
  assert.throws(() => validateOutputStyleAuditDocument(view, {id: 'audit-old', target_video_path: 'media/shot.mp4'}), /不匹配/);
  assert.throws(() => validateOutputStyleAuditDocument(view, {id: 'audit-1', target_video_path: 'media/other.mp4'}), /不匹配/);
});

test('blocks stale source integrity and unconfirmed style rights', async () => {
  const integrityFailure = await resolveStyleGenerationReference(linkedSource({integrity: {state: 'changed'}}));
  const rightsFailure = await resolveStyleGenerationReference(linkedSource({
    manifest: {reference: {style_transfer_declaration: {commercial_use: true, reference_rights_confirmed: false, risk_items_reviewed: true, has_brand_assets: false, has_people: false, has_third_party_music: false}}},
  }));

  assert.equal(integrityFailure.state, 'blocked');
  assert.equal(rightsFailure.state, 'blocked');
  assert.equal((await resolveStyleGenerationReference({})).state, 'none');
});
