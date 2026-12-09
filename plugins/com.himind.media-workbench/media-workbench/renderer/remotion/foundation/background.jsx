// foundation/background.jsx —— 所有镜头共用的底。
export function Background({palette, px, pattern}) {
  if (pattern === 'blueprint') {
    const minor = px(48);
    const major = px(240);
    return <div style={{
      position: 'absolute',
      inset: 0,
      backgroundColor: palette.bg0,
      backgroundImage: `linear-gradient(${palette.line}55 1px, transparent 1px),
        linear-gradient(90deg, ${palette.line}55 1px, transparent 1px),
        linear-gradient(${palette.line}bb 1px, transparent 1px),
        linear-gradient(90deg, ${palette.line}bb 1px, transparent 1px)`,
      backgroundSize: `${minor}px ${minor}px, ${minor}px ${minor}px, ${major}px ${major}px, ${major}px ${major}px`,
    }}>
      <div style={{position: 'absolute', inset: px(75), border: `1px solid ${palette.line}`}} />
    </div>;
  }
  if (pattern === 'swiss') {
    return <div style={{position: 'absolute', inset: 0, backgroundColor: palette.bg0}}>
      <div style={{position: 'absolute', top: px(102), left: px(112), right: px(112), borderTop: `${px(5)}px solid ${palette.text}`}} />
      <div style={{position: 'absolute', top: px(103), left: px(112), bottom: px(140), borderLeft: `1px solid ${palette.line}`}} />
      <div style={{position: 'absolute', top: px(102), left: px(112), width: px(270), borderTop: `${px(10)}px solid ${palette.accent}`}} />
    </div>;
  }
  if (pattern === 'keynote') {
    return <div style={{
      position: 'absolute',
      inset: 0,
      background: `radial-gradient(ellipse at 50% 30%, ${palette.bg1}, ${palette.bg0} 68%)`,
    }} />;
  }
  return (
    <>
      <div
        style={{
          position: 'absolute',
          inset: 0,
          background: `linear-gradient(180deg, ${palette.bg0} 0%, ${palette.bg1} 42%, ${palette.bg2} 74%, ${palette.bg0} 100%)`,
        }}
      />
      <div
        style={{
          position: 'absolute',
          top: -px(240),
          left: '50%',
          transform: 'translateX(-50%)',
          width: px(1500),
          height: px(900),
          background: `radial-gradient(ellipse, ${palette.accent}22, transparent 70%)`,
          filter: `blur(${px(60)}px)`,
        }}
      />
      <div
        style={{
          position: 'absolute',
          inset: 0,
          backgroundImage: `radial-gradient(circle at 1px 1px, ${palette.line} 1px, transparent 0)`,
          backgroundSize: `${px(54)}px ${px(54)}px`,
          opacity: 0.7,
        }}
      />
    </>
  );
}
