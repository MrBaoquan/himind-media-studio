export type ConfirmedCoverCopy = {
  candidate: string;
  title: string;
  detail: string;
};

function text(value: unknown) {
  return typeof value === 'string' ? value.trim() : '';
}

export function parseConfirmedCoverCopy(source: string): ConfirmedCoverCopy {
  let value: any;
  try {
    value = JSON.parse(source);
  } catch {
    throw new Error('文案 JSON 无法解析，请粘贴封面标题助手输出的完整 JSON。');
  }
  if (!value || value.schema_version !== 1) {
    throw new Error('文案不是 cover-copy.v1 格式。');
  }
  const candidate = text(value?.selected_candidate).toUpperCase();
  if (!/^[A-F]$/.test(candidate)) {
    throw new Error('文案缺少已确认候选编号 A–F。');
  }
  const title = text(value?.cover_copy?.main);
  const detail = text(value?.cover_copy?.sub);
  if (title.length < 4 || Array.from(title).length > 30 || Array.from(detail).length > 40) {
    throw new Error('主标题需为 4–30 字，补充信息不超过 40 字。');
  }
  return {candidate, title, detail};
}
