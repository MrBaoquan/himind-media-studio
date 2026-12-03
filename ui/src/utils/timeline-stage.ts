import type {StudioMode} from '../features/timeline/types';

export interface TimelineStageView {
  stageLabel: '剪辑' | '导出';
  workspaceTitle: string;
  emptyLabel: string;
  emptyHint: string;
  emptyTitle: string;
  emptyMessage: string;
  returnMode: StudioMode;
}

export function timelineStageView(mode: StudioMode): TimelineStageView {
  if (mode === 'deliver') {
    return {
      stageLabel: '导出',
      workspaceTitle: '导出与交付',
      emptyLabel: '时间轴未就绪',
      emptyHint: '时间线是导出与交付的必要条件',
      emptyTitle: '还不能进入导出',
      emptyMessage: '当前项目没有时间轴。请先在剪辑中生成或保存时间线，再回来检查与导出。',
      returnMode: 'pro',
    };
  }
  return {
    stageLabel: '剪辑',
    workspaceTitle: '剪辑工作台',
    emptyLabel: '还没有时间轴',
    emptyHint: '从项目素材开始，不需要手写时间轴',
    emptyTitle: '添加素材开始剪辑',
    emptyMessage: '从资源库导入视频、图片或音频，也可以先建立空白时间线。',
    returnMode: mode,
  };
}