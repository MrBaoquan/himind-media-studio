import type {Timeline} from './types';
import {activeCaptionClips, captionLayout, captionLines} from './caption-layout';
import {useMediaFonts} from './font-picker';
import {captionFontRequest, fontCSS, resolveFontFamily} from './media-fonts';

export function MonitorCaptionLayer({timeline, frame, stageWidth}: {timeline: Timeline; frame: number; stageWidth: number}) {
  const clips = activeCaptionClips(timeline, frame);
  const fonts = useMediaFonts();
  if (!clips.length) return null;
  const scale = stageWidth / captionLayout.reference_width;
  return <div className="program-monitor-caption-layer" data-testid="monitor-caption-layer" aria-label={`画面字幕：${clips.map(clip => clip.text).join(' / ')}`}>
    <div className="program-monitor-captions" data-testid="monitor-captions" style={{left: `${captionLayout.horizontal_margin * 100}%`, right: `${captionLayout.horizontal_margin * 100}%`, bottom: `${captionLayout.bottom_margin * 100}%`,
      fontFamily: `"${captionLayout.font_family}", sans-serif`, fontSize: captionLayout.font_size * scale, lineHeight: captionLayout.line_height, WebkitTextStrokeWidth: captionLayout.outline * scale,
      textShadow: `${captionLayout.shadow * scale}px ${captionLayout.shadow * scale}px 0 #000`}}>
      {clips.flatMap(clip => captionLines(clip.text ?? '').map((line, index) => <span className="program-monitor-caption-line" data-testid="monitor-caption-line" key={`${clip.id}-${index}`} style={{fontFamily: fontCSS(resolveFontFamily(captionFontRequest(clip, timeline.tracks.find(track => track.id === clip.track_id)), fonts.fonts))}}>{line || '\u00a0'}</span>))}
    </div>
  </div>;
}
