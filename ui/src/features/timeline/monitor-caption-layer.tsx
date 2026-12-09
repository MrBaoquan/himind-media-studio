import type {Timeline} from './types';
import {captionLayout, captionRows} from './caption-layout';
import {useMediaFonts} from './font-picker';
import {captionFontRequest, fontCSS, resolveFontFamily} from './media-fonts';

export function MonitorCaptionLayer({timeline, frame, stageWidth}: {timeline: Timeline; frame: number; stageWidth: number}) {
  const rows = captionRows(timeline, frame);
  const fonts = useMediaFonts();
  if (!rows.length) return null;
  const scale = stageWidth / captionLayout.reference_width;
  return <div className="program-monitor-caption-layer" data-testid="monitor-caption-layer" aria-label={`画面字幕：${rows.map(row => row.text).join(' / ')}`}>
    <div data-testid="monitor-captions">
      {rows.map(({clip, text, index, size, align, x, y, centerY, offset}) => <span className="program-monitor-caption-line program-monitor-positioned-caption" data-testid="monitor-caption-line" key={`${clip.id}-${index}`} style={{
        left: `${x * 100}%`, top: `calc(${y * 100}% - ${offset * scale}px)`,
        transform: `translate(${align === 'left' ? 0 : align === 'right' ? -100 : -50}%, ${centerY ? -50 : -100}%)`,
        fontFamily: fontCSS(resolveFontFamily(captionFontRequest(clip, timeline.tracks.find(track => track.id === clip.track_id)), fonts.fonts)),
        fontSize: size * scale, lineHeight: captionLayout.line_height, WebkitTextStrokeWidth: captionLayout.outline * scale,
        textShadow: `${captionLayout.shadow * scale}px ${captionLayout.shadow * scale}px 0 #000`,
        color: clip.text_style?.color, fontWeight: clip.text_style?.bold ? 700 : 400,
      }}>{text || '\u00a0'}</span>)}
    </div>
  </div>;
}
