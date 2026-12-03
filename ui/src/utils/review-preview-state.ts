export type ReviewPreviewView = {
  state: 'ready' | 'loading' | 'error' | 'unavailable' | 'empty' | 'stale';
  headline: string;
  emptyTitle: string;
};

export function reviewPreviewView(input: {
  selected: boolean;
  imageReady: boolean;
  loading: boolean;
  error: string;
  projectStatus?: string;
}): ReviewPreviewView {
  if (input.imageReady) {
    return {state: 'ready', headline: '审片画面已生成', emptyTitle: ''};
  }
  if (input.selected && input.error) {
    return {state: 'error', headline: '审片画面读取失败', emptyTitle: '审片画面读取失败'};
  }
  if (input.selected) {
    return {state: 'loading', headline: '正在读取审片画面', emptyTitle: '正在读取审片画面'};
  }
  if (input.projectStatus === 'stale') {
    return {state: 'stale', headline: '源码已变化，审片画面需要重新生成', emptyTitle: '审片画面已过期，需要重新生成'};
  }
  if (input.projectStatus === 'ready') {
    return {state: 'unavailable', headline: '审片记录已生成，但没有可显示的画面文件', emptyTitle: '没有找到可显示的审片画面'};
  }
  return {state: 'empty', headline: '尚未生成审片画面', emptyTitle: '还没有审片画面'};
}
