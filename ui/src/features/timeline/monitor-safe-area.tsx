import {douyin, headingBottom} from './douyin-safe-area';

export function MonitorSafeArea() {
  const [x, y, w, h] = douyin.core;
  return <svg className="program-monitor-douyin-safe-area" viewBox={`0 0 ${douyin.width} ${douyin.height}`} preserveAspectRatio="xMidYMid meet" aria-hidden="true" data-testid="monitor-douyin-safe-area">
    <path fillRule="evenodd" d={`M0 0H${douyin.width}V${douyin.height}H0Z M${x} ${y}h${w}v${h}h-${w}Z`} fill="#E5A442" fillOpacity=".15" />
    {douyin.occlusions.map(([left, top, width, height]) =>
      <rect key={top} x={left} y={top} width={width} height={height} fill="#BB273F" fillOpacity=".36" />)}
    <rect x={x} y={y} width={w} height={h} fill="none" stroke="#032F2B" strokeOpacity=".65" strokeWidth="2" vectorEffect="non-scaling-stroke" />
    <path d={`M${x+w} ${y}H${douyin.width-x}V${headingBottom}H${x+w} M${douyin.width/2} ${y}V${headingBottom}`} stroke="#FFD481" fill="none" strokeDasharray="6 5" vectorEffect="non-scaling-stroke"/>
    <rect x={x} y={y} width={w} height={h} fill="none" stroke="#80E2BE" strokeWidth="1.5" strokeDasharray="5 4" vectorEffect="non-scaling-stroke" />
  </svg>;
}
