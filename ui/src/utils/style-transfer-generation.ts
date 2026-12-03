type StyleGenerationReference = {
  state: 'none' | 'ready' | 'blocked';
  message?: string;
  prompt_suffix: string;
  fingerprint: string;
  lineage?: Record<string, any>;
};

function asRecord(value: unknown): Record<string, any> {
  return value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};
}

function asText(value: unknown): string {
  return typeof value === 'string' ? value.trim() : '';
}

function canonicalValue(value: any): any {
  if (Array.isArray(value)) return value.map(canonicalValue);
  if (!value || typeof value !== 'object') return value;
  return Object.fromEntries(Object.keys(value).sort().map((key) => [key, canonicalValue(value[key])]));
}

export async function styleProfileFingerprint(value: unknown): Promise<string> {
  const source = new TextEncoder().encode(JSON.stringify(canonicalValue(asRecord(value))));
  const digest = await globalThis.crypto.subtle.digest('SHA-256', source);
  return Array.from(new Uint8Array(digest), (byte) => byte.toString(16).padStart(2, '0')).join('');
}

function normalizedPath(value: unknown): string {
  return asText(value).replaceAll('\\', '/').replace(/^(?:\.\/)+/, '');
}

function blocked(message: string): StyleGenerationReference {
  return {state: 'blocked', message, prompt_suffix: '', fingerprint: ''};
}

export async function resolveStyleGenerationReference(sourceManifestValue: unknown): Promise<StyleGenerationReference> {
  const sourceManifest = asRecord(sourceManifestValue);
  const transfer = asRecord(sourceManifest.style_transfer);
  const profileID = asText(transfer.style_profile_id);
  if (!profileID) return {state: 'none', prompt_suffix: '', fingerprint: ''};

  const profileProjection = asRecord(transfer.profile);
  const profile = asRecord(profileProjection.record);
  const manifest = asRecord(sourceManifest.manifest);
  const reference = asRecord(manifest.reference);
  const declaration = asRecord(reference.style_transfer_declaration);
  const source = asRecord(profile.source);
  const manifestHash = asText(sourceManifest.manifest_sha256).toLowerCase();
  const sourceHash = asText(source.sha256).toLowerCase();

  if (sourceManifest.integrity?.state !== 'verified' || transfer.profile_record_state !== 'ready'
    || profileProjection.state !== 'ready' || profileProjection.source_hash_match !== 'match') {
    return blocked('风格参考未通过来源完整性或画像版本核对，请重新读取来源记录。');
  }
  if (profile.schema !== 'himind.style-profile.v1' || profile.id !== profileID
    || !/^[a-f0-9]{64}$/.test(manifestHash) || !/^[a-f0-9]{64}$/.test(sourceHash)) {
    return blocked('风格画像或来源版本信息不完整，请重新分析并关联来源记录。');
  }
  if (declaration.reference_rights_confirmed !== true || declaration.risk_items_reviewed !== true
    || typeof declaration.commercial_use !== 'boolean' || typeof declaration.has_brand_assets !== 'boolean'
    || typeof declaration.has_people !== 'boolean' || typeof declaration.has_third_party_music !== 'boolean') {
    return blocked('风格参考的权利声明或风险核对尚未完成。');
  }

  const rules = (Array.isArray(profile.dimensions) ? profile.dimensions : [])
    .filter((dimension: any) => dimension?.transferable === true && asText(dimension.dimension).startsWith('visual.'))
    .map((dimension: any) => ({dimension: asText(dimension.dimension), rule: asText(dimension.rule)}))
    .filter((dimension: any) => dimension.dimension && dimension.rule)
    .slice(0, 5);
  if (!rules.length) return blocked('当前画像没有可用于镜头生成的视觉规则。');

  const luminanceLabels: Record<string, string> = {low: '低调光', 'low-key': '低调光', balanced: '均衡明暗', high: '高调光', 'high-key': '高调光'};
  const saturationLabels: Record<string, string> = {muted: '低饱和', balanced: '自然饱和度', vivid: '鲜明饱和度'};
  const visual = asRecord(profile.visual);
  const traits = [
    luminanceLabels[asText(visual.luminance_key)],
    saturationLabels[asText(visual.saturation_level)],
  ].filter(Boolean);
  const promptSuffix = [
    '',
    '视觉风格指引（仅迁移抽象视觉规律）:',
    ...traits.map((trait) => `- ${trait}`),
    ...rules.map((item: any) => `- ${item.rule}`),
    '请按当前镜头描述重新创作主体、动作、构图与镜头内容；不要复刻参考视频中的具体画面、人物、品牌、文字或镜头顺序。',
  ].join('\n');
  const sourceManifestRef = asText(sourceManifest.source_manifest_ref);
  if (!sourceManifestRef) return blocked('来源记录编号缺失，请重新读取来源记录。');

  const sourceStyleAuditID = asText(transfer.originality_report_id);
  const profileFingerprint = await styleProfileFingerprint(profile);
  const lineage: Record<string, any> = {
    schema: 'himind.style-transfer-reference.v1',
    source_manifest_ref: sourceManifestRef,
    source_manifest_sha256: manifestHash,
    source_video_sha256: sourceHash,
    style_profile_id: profileID,
    style_profile_schema: profile.schema,
    style_profile_analyzer_version: asText(profile.analyzer_version),
    style_profile_created_at: asText(profile.created_at),
    style_profile_fingerprint: profileFingerprint,
    style_profile_path: asText(profileProjection.artifact_path),
    applied_rules: rules,
    guidance_text: promptSuffix.trim(),
    style_transfer_declaration: {
      commercial_use: declaration.commercial_use,
      reference_rights_confirmed: declaration.reference_rights_confirmed,
      risk_items_reviewed: declaration.risk_items_reviewed,
      has_brand_assets: declaration.has_brand_assets,
      has_people: declaration.has_people,
      has_third_party_music: declaration.has_third_party_music,
    },
  };
  if (sourceStyleAuditID) lineage.reference_style_audit_id = sourceStyleAuditID;

  return {
    state: 'ready',
    prompt_suffix: promptSuffix,
    fingerprint: [profileID, profileFingerprint, manifestHash, sourceHash, JSON.stringify(rules)].join('|'),
    lineage,
  };
}

export function prepareOutputStyleAudit(styleReferenceValue: unknown, workspaceRoot: string, targetVideoPath: string) {
  const lineage = asRecord(styleReferenceValue);
  const declaration = asRecord(lineage.style_transfer_declaration);
  const profileID = asText(lineage.style_profile_id);
  const profilePath = asText(lineage.style_profile_path);
  const targetPath = normalizedPath(targetVideoPath);
  const profileFingerprint = asText(lineage.style_profile_fingerprint);
  if (!profileID || !profilePath || !/^[a-f0-9]{64}$/.test(profileFingerprint) || !targetPath) {
    return {state: 'blocked' as const, message: '风格画像版本或已挂载视频路径缺失。', target_video_path: targetPath};
  }
  if (declaration.reference_rights_confirmed !== true || declaration.risk_items_reviewed !== true
    || typeof declaration.commercial_use !== 'boolean' || typeof declaration.has_brand_assets !== 'boolean'
    || typeof declaration.has_people !== 'boolean' || typeof declaration.has_third_party_music !== 'boolean') {
    return {state: 'blocked' as const, message: '风格参考用途与风险声明不完整。', target_video_path: targetPath};
  }
  return {
    state: 'ready' as const,
    profile_id: profileID,
    profile_fingerprint: profileFingerprint,
    target_video_path: targetPath,
    request: {
      workspace_root: workspaceRoot,
      profile_path: profilePath,
      video_path: targetPath,
      sample_count: 8,
      scene_threshold: 0.2,
      commercial_use: declaration.commercial_use,
      reference_rights_confirmed: declaration.reference_rights_confirmed,
      has_brand_assets: declaration.has_brand_assets,
      has_people: declaration.has_people,
      has_third_party_music: declaration.has_third_party_music,
    },
  };
}

export async function validateOutputStyleAuditProfile(preparation: ReturnType<typeof prepareOutputStyleAudit>, profileValue: unknown) {
  if (preparation.state !== 'ready') return {state: 'blocked' as const, message: preparation.message};
  const profile = asRecord(profileValue);
  if (profile.schema !== 'himind.style-profile.v1' || asText(profile.id) !== preparation.profile_id
    || await styleProfileFingerprint(profile) !== preparation.profile_fingerprint) {
    return {state: 'blocked' as const, message: '风格画像文件已变化，请重新读取来源记录后再审计。'};
  }
  return {state: 'ready' as const};
}

export function projectOutputStyleAudit(preparation: ReturnType<typeof prepareOutputStyleAudit>, resultValue: unknown) {
  if (preparation.state !== 'ready') throw new Error(preparation.message);
  const result = asRecord(resultValue);
  const report = asRecord(result.report);
  const reportPath = normalizedPath(result.report_path);
  const decision = asText(report.decision);
  if (!asText(report.id) || !reportPath || report.reference_profile_id !== preparation.profile_id
    || normalizedPath(report.target_video_path) !== preparation.target_video_path
    || !['approved', 'needs_review', 'blocked'].includes(decision)) {
    throw new Error('风格审计报告与本次画像或目标视频不匹配。');
  }
  return {
    output_style_audit_state: 'completed',
    output_style_audit_id: asText(report.id),
    output_style_audit_path: reportPath,
    output_style_audit_decision: decision,
    output_style_audit_review_state: report.manual_review_required === true || decision !== 'approved' ? 'required' : 'not_required',
    output_style_audit_target_video_path: preparation.target_video_path,
    output_style_audit_reference_profile_id: preparation.profile_id,
    output_style_audit_reference_profile_fingerprint: preparation.profile_fingerprint,
    output_style_audit_target_profile_id: asText(report.target_profile_id),
    output_style_audit_target_profile_path: normalizedPath(report.target_profile_path),
  };
}

export function failedOutputStyleAudit(targetVideoPath: string, reason: string) {
  return {
    output_style_audit_state: 'failed',
    output_style_audit_review_state: 'pending',
    output_style_audit_target_video_path: normalizedPath(targetVideoPath),
    output_style_audit_error: asText(reason).slice(0, 600) || '风格审计未完成',
  };
}

export type OutputStyleAuditPresentation = {
  state: 'none' | 'pending' | 'completed' | 'failed';
  decision: string;
  review_state: string;
  label: string;
  tone: 'ok' | 'warn' | 'err' | 'muted';
  report_id: string;
  report_path: string;
  target_video_path: string;
  error: string;
};

export function presentOutputStyleAudit(manifestValue: unknown): OutputStyleAuditPresentation {
  const manifest = asRecord(manifestValue);
  const reference = asRecord(manifest.style_transfer_reference);
  const state = asText(manifest.output_style_audit_state) as OutputStyleAuditPresentation['state'];
  const decision = asText(manifest.output_style_audit_decision);
  const reviewState = asText(manifest.output_style_audit_review_state);
  const reportID = asText(manifest.output_style_audit_id);
  const reportPath = normalizedPath(manifest.output_style_audit_path);
  const targetVideoPath = normalizedPath(manifest.output_style_audit_target_video_path);
  const error = asText(manifest.output_style_audit_error);
  const hasReference = Boolean(asText(reference.style_profile_id));
  if (!hasReference && !state && !decision && !reportID && !error) {
    return {state: 'none', decision: '', review_state: '', label: '未进行', tone: 'muted', report_id: '', report_path: '', target_video_path: '', error: ''};
  }
  if (state === 'failed' || error) {
    return {state: 'failed', decision, review_state: reviewState || 'pending', label: '审计失败', tone: 'err', report_id: reportID, report_path: reportPath, target_video_path: targetVideoPath, error: error || '风格审计未完成'};
  }
  if (state !== 'completed') {
    return {state: 'pending', decision, review_state: reviewState || 'pending', label: '等待审计', tone: 'muted', report_id: reportID, report_path: reportPath, target_video_path: targetVideoPath, error: ''};
  }
  if (decision === 'approved' && reviewState !== 'required') {
    return {state: 'completed', decision, review_state: reviewState || 'not_required', label: '通过', tone: 'ok', report_id: reportID, report_path: reportPath, target_video_path: targetVideoPath, error: ''};
  }
  if (decision === 'approved') {
    return {state: 'completed', decision, review_state: reviewState, label: '待复核', tone: 'warn', report_id: reportID, report_path: reportPath, target_video_path: targetVideoPath, error: ''};
  }
  if (decision === 'blocked') {
    return {state: 'completed', decision, review_state: reviewState || 'required', label: '需要修改', tone: 'err', report_id: reportID, report_path: reportPath, target_video_path: targetVideoPath, error: ''};
  }
  return {state: 'completed', decision, review_state: reviewState || 'required', label: '待复核', tone: 'warn', report_id: reportID, report_path: reportPath, target_video_path: targetVideoPath, error: ''};
}

export function validateOutputStyleAuditDocument(expected: OutputStyleAuditPresentation, reportValue: unknown): Record<string, any> {
  const report = asRecord(reportValue);
  if (!expected.report_id || !expected.target_video_path || asText(report.id) !== expected.report_id
    || normalizedPath(report.target_video_path) !== expected.target_video_path) {
    throw new Error('审计报告与当前版本或目标视频不匹配。');
  }
  return report;
}
