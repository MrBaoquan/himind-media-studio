import {useMemo, useState} from 'react';
import {AlertTriangle, CheckCircle2, Clapperboard, Database, Route, Target} from 'lucide-react';
import type {VideoPlan} from '../types';
import {Badge, Empty, SectionLabel} from '../components/ui';
import {humanizeDataKey, humanizeRole, humanizeShot, humanizeStructure, humanizeStyle} from '../utils/userFacing';

function shotTone(id?: string) {
  if (!id) return 'var(--fg-dim)';
  if (id.includes('quote')) return 'var(--warn)';
  if (id.includes('map') || id.includes('route') || id.includes('choropleth')) return 'var(--ok)';
  if (id.includes('big') || id.includes('compare') || id.includes('bar') || id.includes('leaderboard')) return 'var(--accent)';
  return 'var(--accent-line)';
}

function tags(values?: string[]) {
  if (!values || values.length === 0) return null;
  return (
    <div className="flex flex-wrap gap-1.5">
      {values.map((value) => (
        <span key={value} className="badge">{value}</span>
      ))}
    </div>
  );
}

function kv(label: string, value?: string | number) {
  if (value === undefined || value === null || value === '') return null;
  return (
    <div className="flex items-baseline justify-between gap-3 py-0.5">
      <span className="text-[10.5px]" style={{color: 'var(--fg-dim)'}}>{label}</span>
      <span className="text-right text-[11px]" style={{color: 'var(--fg-muted)'}}>{value}</span>
    </div>
  );
}

export function PlanPane({plan, selectedShotIndex = null, onSelectShot, onContinue}: {plan?: VideoPlan | null; selectedShotIndex?: number | null; onSelectShot?: (index: number) => void; onContinue?: () => void}) {
  const shots = plan?.storyboard?.shots ?? [];
  const [shotQuery, setShotQuery] = useState('');
  const [shotFilter, setShotFilter] = useState('all');
  const [jumpValue, setJumpValue] = useState('');
  const shotTypes = useMemo(
    () => Array.from(new Set(shots.map((shot) => shot.shot).filter(Boolean))),
    [shots],
  );
  const visibleShots = useMemo(
    () => shots.map((shot, index) => ({shot, index})).filter(({shot}) => {
      const haystack = `${shot.title ?? ''} ${shot.shot ?? ''} ${shot.role ?? ''} ${shot.rationale ?? ''}`.toLowerCase();
      if (shotQuery.trim() && !haystack.includes(shotQuery.trim().toLowerCase())) return false;
      if (shotFilter !== 'all' && shot.shot !== shotFilter) return false;
      return true;
    }),
    [shots, shotQuery, shotFilter],
  );
  function jumpToPlanShot() {
    const target = Number(jumpValue);
    if (!Number.isFinite(target) || target < 1 || target > shots.length) return;
    setShotQuery('');
    setShotFilter('all');
    setJumpValue('');
    requestAnimationFrame(() => document.getElementById(`plan-shot-${target - 1}`)?.scrollIntoView({block: 'center'}));
  }
  if (!plan) {
    return <Empty title="还没有可审阅的创意" hint="先生成创意、脚本和分镜，再回来检查" />;
  }
  const narrative = plan.narrative ?? {};
  const brief = plan.brief ?? {};
  const presentation = plan.presentation ?? {};
  const totalSeconds = shots.reduce((sum, shot) => sum + (Number(shot.duration_seconds) || 0), 0);

  return (
    <div className="h-full overflow-auto px-4 pb-8">
      <div className="flex items-start gap-3 py-4">
        <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg" style={{background: 'var(--accent-soft)', color: 'var(--accent)'}}>
          <Target size={17} />
        </div>
        <div className="min-w-0 flex-1">
          <div className="text-[14px] font-semibold">{presentation.title || narrative.thesis || '未命名创意'}</div>
          <div className="mt-1 text-[11px]" style={{color: 'var(--fg-dim)'}}>
            {humanizeStructure(narrative.structure)} · {shots.length} 个镜头 · {totalSeconds}s
          </div>
        </div>
        <Badge tone="accent">{humanizeStyle(presentation.style_id)}</Badge>
        {onContinue ? <button type="button" className="btn btn-primary" onClick={onContinue}>进入分镜</button> : null}
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        <section className="surface p-3">
          <SectionLabel>创作需求</SectionLabel>
          <div className="text-[12px] leading-relaxed">{brief.goal || '—'}</div>
          <div className="mt-2 space-y-1">
            {kv('受众', brief.audience)}
            {kv('平台', brief.platform)}
            {kv('语气', brief.tone)}
            {kv('目标时长', brief.duration_seconds ? `${brief.duration_seconds}s` : undefined)}
          </div>
          {tags(brief.must_include) ? <div className="mt-2">{tags(brief.must_include)}</div> : null}
        </section>

        <section className="surface p-3">
          <SectionLabel>讲述方式</SectionLabel>
          <div className="text-[12px] leading-relaxed">{narrative.thesis || '—'}</div>
          <div className="mt-2 flex items-center gap-2 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>
            <Route size={12} />
            {humanizeStructure(narrative.structure)}
          </div>
          {narrative.required_data?.length ? (
            <div className="mt-3">
              <div className="mb-1 flex items-center gap-1 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>
                <Database size={11} /> 所需数据
              </div>
              {tags(narrative.required_data.map(humanizeDataKey))}
            </div>
          ) : null}
        </section>
      </div>

      {(narrative.key_points?.length || narrative.constraints?.length || narrative.risk_notes?.length) ? (
        <section className="surface mt-3 p-3">
          <SectionLabel>依据与限制</SectionLabel>
          <div className="space-y-1.5">
            {(narrative.key_points ?? []).map((point) => (
              <div key={point.claim} className="flex items-start gap-2 text-[11.5px]">
                <CheckCircle2 size={12} className="mt-[2px] shrink-0" style={{color: 'var(--ok)'}} />
                <span className="min-w-0 flex-1">{point.claim}</span>
                {point.evidence_ref ? <span className="shrink-0 text-[9.5px]" style={{color: 'var(--fg-dim)'}}>来源已关联</span> : null}
              </div>
            ))}
            {(narrative.constraints ?? []).map((item) => (
              <div key={item} className="text-[10.5px]" style={{color: 'var(--fg-muted)'}}>· {item}</div>
            ))}
            {(narrative.risk_notes ?? []).map((item) => (
              <div key={item} className="flex items-start gap-2 text-[10.5px]" style={{color: 'var(--warn)'}}>
                <AlertTriangle size={11} className="mt-[2px] shrink-0" />
                <span>{item}</span>
              </div>
            ))}
          </div>
        </section>
      ) : null}

      <section className="surface mt-3 p-3">
        <SectionLabel trailing={<span>{totalSeconds}s</span>}>分镜</SectionLabel>
        <div className="mb-2 space-y-1.5">
          <input className="field" value={shotQuery} onChange={(event) => setShotQuery(event.target.value)} placeholder="搜索镜头标题 / 类型" aria-label="搜索分镜镜头" />
          <div className="flex items-center gap-1.5">
            <select className="field min-w-0 flex-1" value={shotFilter} onChange={(event) => setShotFilter(event.target.value)} aria-label="筛选分镜镜头类型">
              <option value="all">全部类型</option>
              {shotTypes.map((type) => <option key={type} value={type}>{humanizeShot(type)}</option>)}
            </select>
            <input className="field w-14" type="number" min={1} max={shots.length} value={jumpValue} onChange={(event) => setJumpValue(event.target.value)} onKeyDown={(event) => { if (event.key === 'Enter') jumpToPlanShot(); }} placeholder="#" aria-label="跳转到分镜序号" />
            <button type="button" className="btn" onClick={jumpToPlanShot} disabled={!jumpValue}>跳转</button>
          </div>
          <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>显示 {visibleShots.length}/{shots.length}</div>
        </div>
        <div className="space-y-2">
          {visibleShots.map(({shot, index}) => (
            <button id={`plan-shot-${index}`} key={`${shot.shot}-${index}`} type="button" className="w-full rounded-lg p-2.5 text-left" data-active={selectedShotIndex === index} onClick={() => onSelectShot?.(index)} style={{background: selectedShotIndex === index ? 'var(--accent-soft)' : 'var(--ink-950)', border: `1px solid ${selectedShotIndex === index ? 'var(--accent-line)' : 'var(--line)'}`, borderLeft: `3px solid ${shotTone(shot.shot)}`}}>
              <div className="flex items-center gap-2">
                <span className="flex h-5 w-5 items-center justify-center rounded text-[10px] font-semibold" style={{background: 'var(--accent-soft)', color: 'var(--accent)'}}>
                  {String(index + 1).padStart(2, '0')}
                </span>
                <Clapperboard size={12} style={{color: 'var(--fg-dim)'}} />
                <span className="text-[11px] font-medium">{humanizeShot(shot.shot)}</span>
                <span className="badge">{humanizeRole(shot.role)}</span>
                <span className="ml-auto text-[10.5px]" style={{color: 'var(--fg-dim)'}}>{shot.duration_seconds}s</span>
              </div>
              <div className="mt-1.5 flex flex-wrap gap-2 text-[10.5px]" style={{color: 'var(--fg-dim)'}}>
                {shot.beat_id ? <span title="可从项目记录打开来源创作稿查看对应节拍">已关联脚本节拍</span> : null}
                {shot.claim_refs?.length ? <span>事实依据：{shot.claim_refs.length} 项</span> : null}
                {shot.data_binding ? <span>内容已绑定</span> : null}
                {shot.title ? <span>标题: {shot.title}</span> : null}
              </div>
              {shot.rationale ? <div className="mt-1 text-[10.5px] leading-relaxed" style={{color: 'var(--fg-muted)'}}>{shot.rationale}</div> : null}
            </button>
          ))}
          {!visibleShots.length ? <div className="text-[11px]" style={{color: 'var(--fg-dim)'}}>{shots.length ? '没有匹配的镜头' : '没有镜头'}</div> : null}
        </div>
      </section>

      <section className="surface mt-3 p-3">
        <SectionLabel>输出信息</SectionLabel>
        <div className="grid gap-x-6 md:grid-cols-2">
          {kv('标题', presentation.title)}
          {kv('副标题', presentation.subtitle)}
          {kv('来源', presentation.source)}
          {kv('转场时长', presentation.transition_frames ? `${presentation.transition_frames} 帧` : undefined)}
        </div>
      </section>
    </div>
  );
}
