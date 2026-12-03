export function createPreviewReadQueue(limit: number) {
  const max = Math.max(1, Math.floor(limit));
  let active = 0;
  const waiting: Array<() => void> = [];

  function run<T>(operation: () => Promise<T>): Promise<T> {
    return new Promise<T>((resolve, reject) => {
      const start = () => {
        active += 1;
        operation().then(resolve, reject).finally(() => {
          active -= 1;
          waiting.shift()?.();
        });
      };
      if (active < max) start();
      else waiting.push(start);
    });
  }

  return {
    run,
    async idle() {
      while (active > 0 || waiting.length > 0) await new Promise((resolve) => setTimeout(resolve, 1));
      return true;
    },
  };
}
