export type StyleAssetPin = {id: string; pack_id: string; version: string; content_sha256: string};

export type StyleConversationReference = {
  id: string;
  name: string;
  effect: string;
  inputs: readonly string[];
  source?: {commit: string; url: string};
  local?: {asset: StyleAssetPin; use: string};
};

export type StyleShot = {id: string; label: string};
export type StyleContext = {
  reference: StyleConversationReference;
  shot?: StyleShot;
  scope: 'project' | 'shot';
};

export function styleReferenceText(reference: StyleConversationReference, shot?: StyleShot): string {
  const local = reference.local;
  return [
    `风格参考：${reference.name}（${reference.id}）`,
    shot ? `使用范围：${shot.label}（镜头 ID：${shot.id}）。` : '使用范围：全片。',
    `画面规则：${reference.effect}`,
    reference.inputs.length ? `所需项目输入：${reference.inputs.join('、')}。` : '',
    local ? `本地资产：${local.asset.pack_id}/${local.asset.id}@${local.asset.version}，内容 SHA-256 ${local.asset.content_sha256}。适用范围：${local.use}。`
      : '可用状态：参考画面规则。没有对应的本地可执行资产，请根据项目素材提出实现方案。',
    reference.source ? `来源：Lemo-Opuscar，提交 ${reference.source.commit}，${reference.source.url}` : '',
  ].filter(Boolean).join('\n');
}

export function creativeConversationMessage(draft: string, reference?: StyleConversationReference, shot?: StyleShot): string {
  const text = draft.trim();
  if (!reference) return text;
  return `${text || '请把这个风格和适用范围写入创作目标，并指出需要准备的素材。'}\n\n${styleReferenceText(reference, shot)}`;
}

export async function copyStyleReference(reference: StyleConversationReference) {
  await navigator.clipboard.writeText(styleReferenceText(reference));
}
