import {useMemo} from 'react';
import type {Timeline} from './types';
import {useMediaFonts} from './font-picker';
import {fontCSS, resolveFontFamily} from './media-fonts';
import {planDouyinText} from './douyin-safe-area';

export function SafeTextAction({timeline, disabled, apply}: {
  timeline: Timeline;
  disabled: boolean;
  apply: (commands: Array<Record<string, unknown>>) => Promise<boolean>;
}) {
  const fonts = useMediaFonts();
  const plan = useMemo(() => {
    if (!fonts.loaded || fonts.error) return null;
    const ctx = document.createElement('canvas').getContext('2d');
    if (!ctx) return null;
    return planDouyinText(timeline, (line, style) => {
      ctx.font = `${style.bold ? 700 : 400} ${style.font_size}px ${fontCSS(resolveFontFamily(style.font_family, fonts.fonts))}`;
      const m = ctx.measureText(line);
      return Math.max(m.width, m.actualBoundingBoxLeft + m.actualBoundingBoxRight);
    });
  }, [timeline, fonts]);
  const count = plan?.commands.length ?? 0;
  const smaller = plan?.smaller ?? 0;
  return <div className="monitor-safe-actions">
    <p>上方金线标出标题中心，绿框用于中下部信息，红色表示遮挡。辅助线不导出。</p>
    <p role="status">{!plan ? fonts.error || (fonts.loaded ? '暂时无法测量文本' : '正在读取字体…') :
      !plan.total ? '没有可检查的文本轨片段' :
      [count ? `${count} 段需要避让` : '', smaller ? `${smaller} 段将缩小字号` : '', plan.locked ? `${plan.locked} 段已锁定` : '', plan.blocked ? `${plan.blocked} 段需手动排版` : ''].filter(Boolean).join('，') || '文本轨均在安全区内'}</p>
    {count > 0 && <button type="button" className="btn" disabled={disabled} title="调整整条时间轴的可编辑文本，不改字幕和原视频，可撤销" onClick={() => {if (plan) void apply(plan.commands);}}>调整 {count} 段文本到安全区</button>}
  </div>;
}
