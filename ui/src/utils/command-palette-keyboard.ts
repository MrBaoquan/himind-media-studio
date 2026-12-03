export function nextEnabledCommandIndex(items: Array<{disabled?: boolean}>, current: number, delta: 1 | -1): number {
  if (!items.length) return -1;
  let index = Number.isInteger(current) ? current : -1;
  for (let step = 0; step < items.length; step += 1) {
    index = (index + delta + items.length) % items.length;
    if (!items[index]?.disabled) return index;
  }
  return -1;
}

export function firstEnabledCommandIndex(items: Array<{disabled?: boolean}>): number {
  return nextEnabledCommandIndex(items, -1, 1);
}
