/** Overlay geometry from the 1080 × 1920 production reference. */
export function MonitorSafeArea() {
  return <svg className="program-monitor-douyin-safe-area" viewBox="0 0 1080 1920" aria-hidden="true" data-testid="monitor-douyin-safe-area">
    <rect x="800" y="810" width="280" height="661" fill="#101621" fillOpacity=".4" />
    <rect x="0" y="1471" width="1080" height="449" fill="#101621" fillOpacity=".4" />
    <path d="M800 810V1471H1080M0 1471H800" fill="none" stroke="#EFC673" strokeWidth="1.5" vectorEffect="non-scaling-stroke" />
    <rect x="90" y="209" width="710" height="1262" fill="none" stroke="#80E2BE" strokeWidth="1.5" strokeDasharray="5 4" vectorEffect="non-scaling-stroke" />
  </svg>;
}
