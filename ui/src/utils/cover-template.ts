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
  aliases?: string[];
};

export function coverTemplateKey(template: Pick<CoverTemplate, 'id' | 'pack_id' | 'pack_version' | 'style_id'>) {
  return [template.id, template.pack_id || '', template.pack_version || '', template.style_id || ''].join('|');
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
