import {Film, RefreshCw} from 'lucide-react';
import {usePreviewBlob} from '../features/timeline/hooks';
import {framePathFor, reviewVideoPath} from './atelier-review-model';

export {framePathFor, reviewVideoPath, reviewShotCopy, reviewRiskSummary, sceneLookup, beatLookup, reviewPrompt, selectedTakeForReview} from './atelier-review-model';

const asArray = (value: any): any[] => Array.isArray(value) ? value : [];
const asRecord = (value: any): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value : {};
const asText = (value: any): string => value === null || value === undefined ? '' : String(value);
export function ReviewFrame({workspaceRoot, shot, index}: {workspaceRoot: string; shot: Record<string, any>; index: number}) {
  const imagePath = framePathFor(shot);
  const videoPath = reviewVideoPath(shot);
  const image = usePreviewBlob(workspaceRoot, imagePath, Boolean(imagePath));
  const video = usePreviewBlob(workspaceRoot, videoPath, Boolean(videoPath && !imagePath));
  const url = image.url || video.url;
  const error = imagePath ? image.error : video.error;
  const loading = imagePath ? image.loading : video.loading;
  const state = error ? 'error' : loading ? 'loading' : url ? 'ready' : 'missing';
  return <div className="atelier-review-frame" data-state={state} data-media-kind={imagePath ? 'image' : videoPath ? 'video' : 'none'}>
    {url ? (imagePath ? <img src={url} alt={`镜头 ${index + 1} 审片画面`} draggable={false} /> : <video src={url} aria-label={`镜头 ${index + 1} 审片视频`} muted playsInline preload="metadata" />) : <div className="atelier-review-frame-empty">{loading ? <RefreshCw size={12} className="animate-spin" /> : <Film size={13} />}<span>{loading ? '正在载入画面…' : error ? '画面暂不可用' : '未登记参考画面'}</span></div>}
  </div>;
}

