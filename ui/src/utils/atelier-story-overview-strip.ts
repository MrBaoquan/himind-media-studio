export type StoryBeatProductionStatus = {
  shotCount: number;
  readyCount: number;
  label: '待分镜' | '待出片' | '制作中' | '已出片';
  tone: 'quiet' | 'attention' | 'progress' | 'ready';
};

export function storyBeatProductionStatus(shots: Array<Record<string, any>>): StoryBeatProductionStatus {
  const shotCount = shots.length;
  if (!shotCount) return {shotCount, readyCount: 0, label: '待分镜', tone: 'quiet'};
  const readyCount = shots.filter((shot) => {
    const takes = Array.isArray(shot?.takes) ? shot.takes : [];
    return takes.some((take) => Boolean(take?.path || take?.artifact_id || take?.id));
  }).length;
  if (readyCount === shotCount) return {shotCount, readyCount, label: '已出片', tone: 'ready'};
  if (readyCount > 0) return {shotCount, readyCount, label: '制作中', tone: 'progress'};
  return {shotCount, readyCount, label: '待出片', tone: 'attention'};
}
