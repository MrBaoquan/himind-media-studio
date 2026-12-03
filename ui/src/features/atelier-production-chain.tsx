import {useEffect, useRef, useState} from 'react';
import {ArrowRight, CheckCircle2, CircleDashed, Crop, Film, Image as ImageIcon, LoaderCircle, Music2, Sparkles} from 'lucide-react';
import {bytesToBlob, readArtifact, readPreviewFile} from '../api/capability';

const asText = (value: unknown) => value === null || value === undefined ? '' : String(value);
const asRecord = (value: unknown): Record<string, any> => value && typeof value === 'object' && !Array.isArray(value) ? value as Record<string, any> : {};

export type CanvasCropAspect = '1:1' | '9:16' | '16:9';

export function AtelierProductionChain({
  workspaceRoot,
  shot,
  media,
  take,
  pending,
  busy,
  dirty,
  onGenerate,
  onCrop,
  onOpenShot,
}: {
  workspaceRoot: string;
  shot: Record<string, any> | null;
  media: Record<string, any>;
  take: Record<string, any> | null;
  pending: boolean;
  busy: boolean;
  dirty: boolean;
  onGenerate?: () => void;
  onCrop?: (sourcePath: string, aspect: CanvasCropAspect) => Promise<boolean | void>;
  onOpenShot?: () => void;
}) {
  const [previewURL, setPreviewURL] = useState('');
  const [previewError, setPreviewError] = useState('');
  const [cropping, setCropping] = useState<CanvasCropAspect | ''>('');
  const objectURL = useRef('');
  const manifest = asRecord(take?.generation_manifest);
  const operation = asText(manifest.operation || manifest.source_operation);
  const artifactID = asText(media.artifact_id || manifest.artifact_id);
  const previewPath = asText(media.preview_path || media.path || take?.path || manifest.preview_path || manifest.path);
  const sourcePath = asText(media.path || media.preview_path || take?.path || manifest.path || manifest.preview_path);
  const generated = Boolean(artifactID || previewPath);
  const kind = asText(media.kind || take?.kind || (asText(shot?.provider) === 'ai.image' ? 'image' : asText(shot?.provider) === 'ai.video' ? 'video' : ''));
  const kindLabel = kind === 'video' ? '视频' : kind === 'audio' ? '音频' : kind === 'image' ? '图片' : '素材';
  const cropped = kind === 'image' && (operation === 'image.crop' || Boolean(asRecord(manifest.crop).width));

  useEffect(() => {
    setPreviewError('');
    if (objectURL.current) {
      URL.revokeObjectURL(objectURL.current);
      objectURL.current = '';
    }
    setPreviewURL('');
    if (!workspaceRoot || (!artifactID && !previewPath) || asText(media.kind) !== 'image') return;
    let cancelled = false;
    void (async () => {
      try {
        let result;
        try {
          result = artifactID
            ? await readArtifact(workspaceRoot, artifactID)
            : await readPreviewFile(workspaceRoot, previewPath);
        } catch (artifactError) {
          // Older takes may point at an inline asset metadata record that was
          // not archived under .himind-media/artifacts. The take path remains
          // a valid local fallback and keeps historical results inspectable.
          if (!artifactID || !previewPath || previewPath === artifactID) throw artifactError;
          result = await readPreviewFile(workspaceRoot, previewPath);
        }
        const next = URL.createObjectURL(bytesToBlob(result.bytes, result.kind || 'image/png'));
        if (cancelled) {
          URL.revokeObjectURL(next);
          return;
        }
        objectURL.current = next;
        setPreviewURL(next);
      } catch (error) {
        if (!cancelled) setPreviewError(error instanceof Error ? error.message : '预览读取失败');
      }
    })();
    return () => {
      cancelled = true;
      if (objectURL.current) {
        URL.revokeObjectURL(objectURL.current);
        objectURL.current = '';
      }
    };
  }, [artifactID, media.kind, previewPath, workspaceRoot]);

  if (!shot) return null;
  const shotID = asText(shot.id);
  const generatorState = pending ? '待保存' : generated ? '已完成' : '待生成';
  const stateTone = generated ? 'ready' : pending ? 'pending' : 'attention';

  async function crop(aspect: CanvasCropAspect) {
    if (!onCrop || !sourcePath) return;
    setCropping(aspect);
    try {
      await onCrop(sourcePath, aspect);
    } finally {
      setCropping('');
    }
  }

  return <section className="atelier-production-chain" data-testid="atelier-production-chain" data-state={stateTone} aria-label="单镜生产链">
    <header className="atelier-production-chain-head">
      <div><Sparkles size={13} /><strong>镜头制作</strong><span>{kindLabel}</span></div>
      <span className="atelier-production-chain-state" data-state={stateTone} data-testid="production-chain-state">{generated ? (cropped ? '已产出裁切结果' : '已产出素材') : pending ? '结果待保存' : '等待生成'}</span>
    </header>
    <div className="atelier-production-chain-steps">
      <article className="atelier-production-step" data-state="done" data-testid="production-chain-step-shot">
        <span className="atelier-production-step-icon"><CircleDashed size={14} /></span>
        <div className="atelier-production-step-copy"><strong>镜头引用</strong><small>{asText(shot.title || shot.visual || shot.shot) || shotID}</small><em>{asText(shot.provider) || '生成方式待定'} · {shotID}</em></div>
      </article>
      <ArrowRight className="atelier-production-arrow" size={13} aria-hidden="true" />
      <article className="atelier-production-step" data-state={generated ? 'done' : pending ? 'pending' : 'attention'} data-testid="production-chain-step-generator">
        <span className="atelier-production-step-icon">{busy ? <LoaderCircle size={14} className="animate-spin" /> : generated ? <CheckCircle2 size={14} /> : <Sparkles size={14} />}</span>
        <div className="atelier-production-step-copy"><strong>{kindLabel}生成</strong><small>{asText(shot.prompt || shot.visual) || '先补充画面描述'}</small><em>{generatorState}{asText(media.source_label) ? ` · ${asText(media.source_label)}` : ''}</em></div>
        {onGenerate && kind === 'image' && shot.provider !== 'ai.video' ? <button type="button" className="btn h-6 px-2 text-[9px]" data-testid="production-chain-generate" disabled={busy || dirty || !asText(shot.prompt || shot.visual)} onClick={onGenerate}>{pending ? '继续生成' : generated ? '再生成' : '生成'}</button> : null}
      </article>
      <ArrowRight className="atelier-production-arrow" size={13} aria-hidden="true" />
      <article className="atelier-production-step" data-state={generated ? 'done' : 'attention'} data-testid="production-chain-step-artifact">
        <span className="atelier-production-step-icon">{kind === 'video' ? <Film size={14} /> : kind === 'audio' ? <Music2 size={14} /> : <ImageIcon size={14} />}</span>
        <div className="atelier-production-step-copy"><strong>{kindLabel}结果</strong><small>{generated ? `${kindLabel}已就绪` : '尚未产出'}</small><em>{asText(media.version_label) || '未登记版本'}</em><details><summary>文件详情</summary><small>{artifactID || previewPath || '尚未产出'}</small></details></div>
        {previewURL ? <img className="atelier-production-thumb" src={previewURL} alt="当前产出预览" draggable={false} /> : null}
        {previewError ? <span className="atelier-production-error" role="alert">预览失败</span> : null}
      </article>
      {kind === 'image' ? <><ArrowRight className="atelier-production-arrow" size={13} aria-hidden="true" />
      <article className="atelier-production-step" data-state={cropped ? 'done' : generated ? 'available' : 'attention'} data-testid="production-chain-step-operation">
        <span className="atelier-production-step-icon"><Crop size={14} /></span>
        <div className="atelier-production-step-copy"><strong>确定性裁切</strong><small>{cropped ? asText(manifest.crop_summary) || '中心裁切完成' : generated ? '选择输出比例' : '等待 Artifact'}</small><em>{cropped ? 'operation · image.crop' : 'operation · 待执行'}</em></div>
        {generated && onCrop && sourcePath ? <div className="atelier-production-crop-actions">
          {(['1:1','9:16','16:9'] as CanvasCropAspect[]).map((aspect) => <button key={aspect} type="button" className="btn h-6 px-1.5 text-[9px]" data-testid={`production-chain-crop-${aspect.replace(':', '-')}`} disabled={busy || dirty || Boolean(cropping)} onClick={() => void crop(aspect)}>{cropping === aspect ? <LoaderCircle size={10} className="animate-spin" /> : null}{aspect}</button>)}
        </div> : null}
      </article></> : null}
      <ArrowRight className="atelier-production-arrow" size={13} aria-hidden="true" />
      <article className="atelier-production-step" data-state={cropped ? 'done' : generated ? 'available' : 'attention'} data-testid="production-chain-step-result">
        <span className="atelier-production-step-icon">{cropped ? <CheckCircle2 size={14} /> : <CircleDashed size={14} />}</span>
        <div className="atelier-production-step-copy"><strong>镜头结果</strong><small>{cropped ? '裁切结果已关联到镜头' : generated ? `${kindLabel}已关联到镜头` : '等待制作结果'}</small><em>{generated ? '可在镜头中查看与选择版本' : '生成后可查看结果'}</em></div>
        {onOpenShot ? <button type="button" className="btn h-6 px-2 text-[9px]" data-testid="production-chain-open-shot" onClick={onOpenShot}>打开镜头</button> : null}
      </article>
    </div>
  </section>;
}
