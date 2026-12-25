import {useLayoutEffect, useRef} from 'react';

// Keep the current shot visible after remounting or stacking the panes. Scroll only its list.
export function useVisibleShot(index: number) {
  const listRef = useRef<HTMLDivElement>(null);
  useLayoutEffect(() => {
    const list = listRef.current;
    if (!list || index < 0) return;
    const reveal = () => {
      const item = list.querySelector<HTMLElement>('[data-active="true"]');
      if (!item) return;
      const bounds = list.getBoundingClientRect();
      const row = item.getBoundingClientRect();
      if (row.top < bounds.top || row.height >= bounds.height) list.scrollTop += row.top - bounds.top;
      else if (row.bottom > bounds.bottom) list.scrollTop += row.bottom - bounds.bottom;
    };
    reveal();
    const observer = new ResizeObserver(reveal);
    observer.observe(list);
    return () => observer.disconnect();
  }, [index]);
  return listRef;
}
