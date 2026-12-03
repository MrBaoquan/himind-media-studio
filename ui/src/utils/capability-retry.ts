export type CapacityRetryOptions = {
  attempts?: number;
  baseDelayMs?: number;
  wait?: (delayMs: number) => Promise<void>;
};

export function isCapacityError(value: unknown): boolean {
  const message = value instanceof Error ? value.message : String(value || '');
  return /invocation limit|调用.*(?:上限|繁忙)|capacity|too many|database is locked|database is busy|schema initialization is busy|sqlite_(?:busy|locked)/i.test(message);
}

/** Recover read-only panel loads from transient host concurrency or ledger contention. */
export async function retryCapacity<T>(
  operation: () => Promise<T>,
  isActive: () => boolean = () => true,
  options: CapacityRetryOptions = {},
): Promise<T> {
  const attempts = Math.max(1, options.attempts ?? 3);
  const baseDelayMs = Math.max(0, options.baseDelayMs ?? 220);
  const wait = options.wait ?? ((delayMs: number) => new Promise<void>((resolve) => window.setTimeout(resolve, delayMs)));
  let lastError: unknown;
  for (let attempt = 0; attempt < attempts; attempt += 1) {
    if (!isActive()) throw new Error('request cancelled');
    try {
      return await operation();
    } catch (error) {
      lastError = error;
      if (!isCapacityError(error) || attempt === attempts - 1) throw error;
      await wait(baseDelayMs * (attempt + 1));
    }
  }
  throw lastError;
}
