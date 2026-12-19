import type {CoverStyleOverrides, CoverTypography} from './cover-preview';

export type CoverTemplate = {
  id: string;
  name: string;
  pack_id?: string;
  pack_version?: string; pack_content_sha256?: string;
  style_id?: string;
  brand_id?: string;
  signature_cn?: string;
  signature_en?: string;
  template_sha256?: string;
  engine_version?: string;
  aspect_ratio?: string;
  fixed_layout?: boolean;
  editable_title_lines?: boolean;
  editor?: {typography: CoverTypography; style: CoverStyleOverrides; fonts: string[]; has_seal: boolean; detail: string};
  aliases?: string[];
};

export function coverTemplateKey(template: Pick<CoverTemplate, 'id' | 'pack_id' | 'pack_version' | 'style_id'>) {
  return [template.id, template.pack_id || '', template.pack_version || '', template.style_id || ''].join('|');
}

export function selectableCoverTemplates(templates: CoverTemplate[]) {
  const latest = new Map<string, string>();
  for (const {pack_id, pack_version} of templates) {
    if (!pack_id || !pack_version) continue;
    const current = latest.get(pack_id);
    if (!current || pack_version.localeCompare(current, undefined, {numeric: true}) > 0) {
      latest.set(pack_id, pack_version);
    }
  }
  return templates.filter(({pack_id, pack_version}) => !pack_id || !latest.has(pack_id) ||
    latest.get(pack_id) === pack_version);
}

export function coverTemplateLabel(template: CoverTemplate) {
  if (template.brand_id === 'yilu-fanhua') {
    return template.style_id === 'chinese-dance' ? '艺路繁华 · 中国舞' : '艺路繁华 · ' + template.name;
  }
  return template.signature_cn ? template.signature_cn + ' · ' + template.name : template.name;
}

export type CoverTemplatePin = Pick<CoverTemplate, 'pack_id' | 'pack_content_sha256' | 'brand_id' | 'template_sha256' | 'engine_version'>;

export function matchesCoverTemplatePin(template: CoverTemplate, pin: CoverTemplatePin) {
  const fields = ['pack_id', 'pack_content_sha256', 'brand_id', 'template_sha256', 'engine_version'] as const;
  return fields.every(field => !pin[field] || pin[field] === template[field]);
}

/** Prefer the current installed template when resolving only a project default.
 * Explicitly saved drafts and approved covers continue using their pinned version. */
export function resolveDefaultCoverTemplate(templates: CoverTemplate[], reference: CoverTemplatePin & {
  template_id?: string; pack_version?: string; style_id?: string;
}) {
  const sameIdentity = templates.filter(template =>
    template.brand_id === reference.brand_id &&
    (!reference.pack_id || template.pack_id === reference.pack_id) &&
    (!reference.style_id || template.style_id === reference.style_id));
  const current = selectableCoverTemplates(sameIdentity).find(template =>
    template.id === reference.template_id) ?? selectableCoverTemplates(sameIdentity)[0];
  if (current) return current;
  return templates.find(template => template.id === reference.template_id && matchesCoverTemplatePin(template, reference));
}

export function resolveSavedCoverTemplate(templates: CoverTemplate[], reference: CoverTemplatePin & {template_id?: string}) {
  return templates.find(template => template.id === reference.template_id && matchesCoverTemplatePin(template, reference));
}

export function coverTemplateReference(template?: CoverTemplate) {
  if (!template) return {};
  return {
    template_id: template.id,
    pack_id: template.pack_id,
    pack_version: template.pack_version,
    pack_content_sha256: template.pack_content_sha256,
    style_id: template.style_id,
    brand_id: template.brand_id,
    template_sha256: template.template_sha256,
    engine_version: template.engine_version,
  };
}
