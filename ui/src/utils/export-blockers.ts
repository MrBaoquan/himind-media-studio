export function exportBlockersText(items: unknown): string {
  if (!Array.isArray(items)) return '';
  return items.map((item: any) => {
    if (typeof item === 'string') return item;
    const message = String(item?.message || item?.code || '').trim();
    const remediation = String(item?.remediation || '').trim();
    return message && remediation ? `${message}；${remediation}` : message || remediation;
  }).filter(Boolean).join('；');
}