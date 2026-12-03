export function inspectNumberDraft(draft: string, current: number, label: string, min?: number, max?: number) {
  const next = Number(draft);
  if (!draft.trim() || !Number.isFinite(next)) return {value: current, changed: false, error: `${label}需要有效数字。`};
  // Merely visiting an existing value must not validate or rewrite legacy data.
  if (next === current) return {value: current, changed: false, error: ''};
  if ((min != null && next < min) || (max != null && next > max)) {
    const error = min != null && max != null ? `${label}应在 ${min}–${max} 之间。`
      : min != null ? `${label}不能小于 ${min}。` : `${label}不能大于 ${max}。`;
    return {value: current, changed: false, error};
  }
  return {value: next, changed: next !== current, error: ''};
}
