import {useLayoutEffect, useRef, useState, type KeyboardEvent} from 'react';
import {Check, Copy, ExternalLink, ImageOff, ListFilter, MessageSquarePlus, Search, X} from 'lucide-react';
import inventory from '../../../skills/video-capability-author/references/methods/style-curation/opuscar-style-inventory.json';
import posterIds from './opuscar-reference-posters.json';
import {copyStyleReference, styleReferenceText, type StyleConversationReference} from './style-conversation';

const posters = new Set<string>(posterIds);
const galleryRoot = 'https://lemomo-ai.github.io/lemo-opuscar/';
const kinds: Record<string, string> = {project_style: '项目风格', project_template: '项目模板', shot_template: '镜头模板'};
const entries = inventory.categories.flatMap(({category, entries}) => entries.map(entry => ({...entry, category})));
type Reference = typeof entries[number];
type LocalStyle = NonNullable<StyleConversationReference['local']>;

function ReferencePoster({entry, large = false}: {entry: Reference; large?: boolean}) {
  const [failed, setFailed] = useState(false);
  return <span className="opuscar-poster">
    {posters.has(entry.id) && !failed
      ? <img src={galleryRoot + 'posters/' + entry.id + '.jpg'} alt={large ? entry.name + '原作效果' : ''}
          loading={large ? 'eager' : 'lazy'} decoding="async" referrerPolicy="no-referrer" onError={() => setFailed(true)} />
      : <span className="opuscar-poster-empty"><ImageOff size={18} aria-hidden="true" />{failed ? '海报暂不可用' : '查看原作'}</span>}
  </span>;
}

export function OpuscarReferences({active, visible, available, openStyle, onUseStyle}: {
  active: boolean;
  visible: boolean;
  available: ReadonlyMap<string, LocalStyle>;
  openStyle: (id: string) => void;
  onUseStyle?: (reference: StyleConversationReference) => void;
}) {
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState('');
  const [selectedId, setSelectedId] = useState('');
  const [localOnly, setLocalOnly] = useState(false);
  const [copyState, setCopyState] = useState<'idle' | 'copied' | 'manual'>('idle');
  const list = useRef<HTMLDivElement>(null);
  const search = useRef<HTMLInputElement>(null);
  const grid = useRef<HTMLDivElement>(null);
  const detail = useRef<HTMLElement>(null);
  const savedScroll = useRef(0);
  const words = query.toLowerCase().trim().split(/\s+/).filter(Boolean);
  const filtered = entries.filter(item => (!category || category === item.category) &&
    (!localOnly || available.has(item.id)) &&
    words.every(word => [item.name, item.name_en, item.id, item.category].some(value => value.toLowerCase().includes(word))));
  const selected = filtered.find(item => item.id === selectedId) ?? filtered[0];
  const reference = selected && {
    id: selected.id, name: selected.name, effect: selected.effect, inputs: selected.inputs,
    source: {commit: inventory.source.commit, url: selected.source_gallery}, local: available.get(selected.id),
  };
  const shown = active && visible;

  useLayoutEffect(() => {
    if (shown && list.current) list.current.scrollTop = savedScroll.current;
  }, [shown]);

  function resetResults() {
    setSelectedId('');
    setCopyState('idle');
    savedScroll.current = 0;
    if (list.current) list.current.scrollTop = 0;
    if (detail.current) detail.current.scrollTop = 0;
  }

  function chooseCategory(value: string) {
    setCategory(value);
    resetResults();
  }

  function chooseEntry(id: string) {
    setSelectedId(id);
    setCopyState('idle');
    if (detail.current) detail.current.scrollTop = 0;
  }

  function moveSelection(event: KeyboardEvent, index: number) {
    const columns = grid.current ? getComputedStyle(grid.current).gridTemplateColumns.split(' ').length : 1;
    const next = ({ArrowLeft: index - 1, ArrowRight: index + 1, ArrowUp: index - columns,
      ArrowDown: index + columns, Home: 0, End: filtered.length - 1} as Record<string, number>)[event.key];
    if (next === undefined) return;
    event.preventDefault();
    const position = Math.max(0, Math.min(filtered.length - 1, next));
    chooseEntry(filtered[position].id);
    grid.current?.querySelectorAll<HTMLButtonElement>('button')[position]?.focus();
  }

  async function copy() {
    if (!reference) return;
    try {
      await copyStyleReference(reference);
      setCopyState('copied');
    } catch {
      setCopyState('manual');
    }
  }

  return <section className="opuscar-reference" hidden={!active} aria-label="Opuscar 风格参考">
    <div className="opuscar-filter">
      <label className="opuscar-search">
        <Search size={16} aria-hidden="true" />
        <input type="search" ref={search} aria-label="搜索 Opuscar 风格" className="field-input" placeholder="搜索风格"
          value={query} onChange={event => {setQuery(event.target.value); resetResults();}} />
      </label>
      <select aria-label="风格分类" className="field-input opuscar-mobile-category" value={category} onChange={event => chooseCategory(event.target.value)}>
        <option value="">全部分类</option>
        {inventory.categories.map(item => <option key={item.category}>{item.category}</option>)}
      </select>
      <button type="button" className="btn opuscar-local-filter" aria-pressed={localOnly}
        onClick={() => {setLocalOnly(!localOnly); resetResults();}}><ListFilter size={15} />本地可用</button>
      <span role="status" className="opuscar-count">{filtered.length} 种风格</span>
    </div>
    <div className="opuscar-content">
      <nav className="opuscar-categories" aria-label="风格分类">
        <button type="button" aria-pressed={!category} onClick={() => chooseCategory('')}>全部分类<span>{entries.length}</span></button>
        {inventory.categories.map(group => <button key={group.category} type="button"
          aria-pressed={category === group.category} onClick={() => chooseCategory(group.category)}>
          {group.category}<span>{group.entries.length}</span>
        </button>)}
      </nav>
      <div className="opuscar-results" ref={list} onScroll={event => {
        if (shown && event.currentTarget.clientHeight) savedScroll.current = event.currentTarget.scrollTop;
      }}>
        {filtered.length ? <div className="opuscar-grid" ref={grid} aria-label="风格结果">
          {filtered.map((entry, index) => <button className="opuscar-card" type="button" key={entry.id}
            aria-label={entry.name} aria-pressed={selected?.id === entry.id} tabIndex={selected?.id === entry.id ? 0 : -1}
            onKeyDown={event => moveSelection(event, index)} onClick={() => chooseEntry(entry.id)}>
            {active ? <ReferencePoster entry={entry} /> : null}
            <span className="opuscar-card-label"><strong>{entry.name}</strong>
              <span>{available.has(entry.id) ? '本地可用' : '原作参考'}</span></span>
          </button>)}
        </div> : <div className="opuscar-empty">
          <Search size={22} aria-hidden="true" />
          <p role="status">暂无匹配风格</p>
          <button type="button" className="btn" onClick={() => {setQuery(''); setCategory(''); setLocalOnly(false); resetResults(); search.current?.focus();}}><X size={14} />清除筛选</button>
        </div>}
      </div>
      {selected && reference ? <section className="opuscar-inspector" aria-label="风格详情">
        <header>
          <h3>{selected.name}</h3>
          <p>{selected.category} · {kinds[selected.target] ?? selected.target} · {reference.local ? '本地可用' : '原作参考'}</p>
        </header>
        <section className="opuscar-detail" ref={detail} aria-label="风格预览与规则">
          {active ? <ReferencePoster key={selected.id} entry={selected} large /> : null}
          <p>{selected.effect}</p>
          <dl>
            <dt>项目输入</dt><dd>{selected.inputs.join('、')}</dd>
            <dt>验收画面</dt><dd>{selected.acceptance}</dd>
          </dl>
          {reference.local ? <button type="button" className="btn opuscar-secondary" onClick={() => openStyle(selected.id)}>查看本地风格</button> : null}
          <a className="opuscar-source" href={selected.source_gallery} target="_blank" rel="noreferrer"><ExternalLink size={14} />查看原作样片</a>
          <p className="opuscar-credit">
            {selected.id === 'memphis-diorama' ? 'EianLu · ' : selected.id === 'crayon-world' ? '2nd1st · ' : ''}
            <a href={galleryRoot} target="_blank" rel="noreferrer">Lemo-Opuscar by Lemomo (LemoLab)</a>
            {posters.has(selected.id) ? <> · <a href="https://creativecommons.org/licenses/by/4.0/" target="_blank" rel="noreferrer">CC BY 4.0</a></> : null}
          </p>
        </section>
        <footer className="opuscar-commands">
          {onUseStyle ? <button type="button" className="btn btn-primary" onClick={() => onUseStyle(reference)}><MessageSquarePlus size={15} />带入 AI 创作</button> : null}
          <button type="button" className="btn" onClick={() => void copy()}>
            {copyState === 'copied' ? <Check size={14} /> : <Copy size={14} />}{copyState === 'copied' ? '已复制' : '复制风格描述'}
          </button>
          {copyState === 'manual' ? <textarea readOnly rows={4} className="field-textarea" aria-label="风格描述"
            ref={field => {field?.focus(); field?.select();}} value={styleReferenceText(reference)} /> : null}
        </footer>
      </section> : null}
    </div>
  </section>;
}
