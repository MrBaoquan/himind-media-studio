'use strict';

const publicBoard = {items: [], topic: '', loading: false};
const discovery = {open: false, metric: '', directions: []};

function openDiscovery(open) {
  discovery.open = open;
  for (const [tab, panel, selected] of [
    ['review-tab', 'review-panel', !open],
    ['discovery-tab', 'discovery-panel', open],
  ]) {
    byId(tab).setAttribute('aria-pressed', String(selected));
    visible(panel, selected);
  }
  if (open) {
    renderDiscovery();
    if (!publicBoard.items.length && !publicBoard.loading) void refreshPublicBoard();
  }
}

function workTopicNames(work) {
  const names = work.topics?.length
    ? work.topics
    : [...title(work).matchAll(/[#＃]([\p{L}\p{N}_·-]{1,48})/gu)].map(match => match[1]);
  return [...new Map(names.map(name => [name.toLowerCase(), name])).values()];
}

function compareCount(a, b) {
  return a === b ? 0 : a > b ? -1 : 1;
}

function topSamples(works, metric) {
  const ranked = works
    .filter(work => digits(work.metrics[metric]))
    .map(work => ({work, value: BigInt(work.metrics[metric])}))
    .sort((a, b) => compareCount(a.value, b.value));
  const hashtags = new Map();
  for (const {work, value} of ranked) {
    for (const name of workTopicNames(work)) {
      const key = name.toLowerCase();
      const sample = hashtags.get(key) || {name, total: 0n, size: 0, first: work};
      sample.total += value;
      sample.size++;
      hashtags.set(key, sample);
    }
  }
  const topics = [...hashtags.values()]
    .sort((a, b) => compareCount(a.total, b.total) || b.size - a.size);
  return {ranked, topics};
}

function rankRow(index, label, value, onClick) {
  const row = element('li');
  const name = element(onClick ? 'button' : 'span', label);
  if (onClick) {
    name.type = 'button';
    name.addEventListener('click', onClick);
  }
  const rank = element('span', String(index + 1));
  rank.setAttribute('aria-hidden', 'true');
  const score = element('span', value);
  score.className = 'rank-value';
  row.append(rank, name, score);
  return row;
}

function showWork(work) {
  openDiscovery(false);
  if (work.id !== state.active) selectWork(work.id);
  byId('open-work').focus();
}

function renderDiscovery() {
  if (!discovery.open) return;
  const works = state.snapshot?.works || [];
  const fields = available();
  if (!fields.includes(discovery.metric)) discovery.metric = fields[0] || '';
  const metric = discovery.metric;
  const control = byId('ranking-metric');
  control.replaceChildren(...(fields.length ? fields : ['']).map(key => {
    const option = element('option', metrics[key] || '暂无指标');
    option.value = key;
    return option;
  }));
  control.value = metric;
  control.disabled = !metric;

  const {ranked, topics} = topSamples(works, metric);
  const range = state.days ? '近 ' + state.days + ' 天' : '全部作品';
  text('ranking-scope', range + ' · ' + works.length + ' 条' +
    (metric ? ' · ' + ranked.length + ' 条含' + metrics[metric] + '数据' : '') +
    (state.snapshot?.next_cursor || state.snapshot?.list_partial ? ' · 同步未完成' : ''));
  byId('top-works').replaceChildren(...ranked.slice(0, 5).map(({work, value}, index) =>
    rankRow(index, title(work), count.format(value), () => showWork(work))));
  byId('top-topics').replaceChildren(...topics.slice(0, 5).map((topic, index) =>
    rankRow(index, '#' + topic.name, topic.size + ' 条 · ' + count.format(topic.total))));
  text('top-works-empty', works.length ? '当前作品暂无可用排行指标。' : '当前范围暂无已同步作品。');
  visible('top-works-empty', !ranked.length);
  visible('top-topics-empty', !topics.length);
  renderDirections(ranked, topics);
}

function createDirections(ranked, topics) {
  const directions = [];
  const best = ranked[0];
  const metric = metrics[discovery.metric];
  if (best?.value > 0n) {
    const midpoint = Math.floor(ranked.length / 2);
    const doubledMedian = ranked[midpoint].value + ranked[Math.floor((ranked.length - 1) / 2)].value;
    const median = count.format(doubledMedian / 2n) + (doubledMedian % 2n ? '.5' : '');
    directions.push({
      title: '为表现最好的作品拍续集',
      action: '补一个新案例或更新进展。开场先交代新变化，再用一处实拍或数据做对比。',
      source: '《' + title(best.work) + '》 · ' + metric + ' ' + count.format(best.value) +
        (ranked.length >= 3 ? ' · 当前样本中位数 ' + median : ''),
    });
  }
  const recurring = topics.find(topic => topic.size > 1 && topic.total > 0n);
  if (recurring) {
    directions.push({
      title: '把 #' + recurring.name + ' 做成系列',
      action: '围绕同一个受众问题，分别做一条入门解释和一条实例复盘。保持题材一致，测试哪种开场更容易获得反馈。',
      source: recurring.size + ' 条作品 · 累计' + metric + ' ' + count.format(recurring.total),
    });
  }
  if (publicBoard.topic) {
    directions.push({
      title: '为「' + publicBoard.topic + '」找一个账号相关角度',
      action: '先找一个受众关心且可核实的问题。用账号已有题材的案例解释热点，明确哪些事实仍需补证。',
      source: '抖音全站热词 · ' + dateLabel(times, publicBoard.updatedAt),
    });
  }
  return directions;
}

function renderDirections(ranked, topics) {
  discovery.directions = createDirections(ranked, topics);
  byId('directions').replaceChildren(...discovery.directions.map(direction => {
    const entry = element('li');
    const source = element('p', direction.source);
    source.className = 'muted';
    entry.append(element('h4', direction.title), element('p', direction.action), source);
    return entry;
  }));
  text('directions-status', discovery.directions.length ? '' : '暂无可推荐方向。');
  visible('copy-directions', Boolean(discovery.directions.length));
}

function renderPublicBoard(focusTopic) {
  const rows = publicBoard.items.map((row, index) => {
    const item = rankRow(index, row.title, displayCount(row.heat), () => {
      publicBoard.topic = publicBoard.topic === row.title ? '' : row.title;
      renderPublicBoard(row.title);
      renderDiscovery();
    });
    const button = item.querySelector('button');
    button.setAttribute('aria-pressed', String(publicBoard.topic === row.title));
    return item;
  });
  byId('hot-topics').replaceChildren(...rows);
  if (focusTopic) rows[publicBoard.items.findIndex(row => row.title === focusTopic)]?.querySelector('button').focus();
}

async function refreshPublicBoard() {
  if (publicBoard.loading) return;
  publicBoard.loading = true;
  byId('load-hot-topics').disabled = true;
  text('hot-board-status', '正在读取热榜…');
  try {
    const result = await douyin('trend.list');
    publicBoard.items = result.items;
    publicBoard.updatedAt = result.updated_at;
    if (!result.items.some(row => row.title === publicBoard.topic)) publicBoard.topic = '';
    text('hot-board-status', '榜单更新 ' + dateLabel(times, result.updated_at) + ' · 热度值');
    renderPublicBoard();
    renderDiscovery();
  } catch {
    text('hot-board-status', publicBoard.items.length
      ? '刷新失败 · 正在显示 ' + dateLabel(times, publicBoard.updatedAt) + ' 的热榜'
      : '暂时无法读取热榜，请稍后重试。');
  } finally {
    publicBoard.loading = false;
    byId('load-hot-topics').disabled = false;
  }
}

byId('review-tab').addEventListener('click', () => openDiscovery(false));
byId('discovery-tab').addEventListener('click', () => openDiscovery(true));
byId('ranking-metric').addEventListener('change', event => {
  discovery.metric = event.target.value;
  renderDiscovery();
});
document.addEventListener('douyin:snapshot', renderDiscovery);
byId('load-hot-topics').addEventListener('click', refreshPublicBoard);
byId('copy-directions').addEventListener('click', async () => {
  try {
    const copy = discovery.directions.map(direction => [direction.title, direction.action, direction.source].join('\n')).join('\n\n');
    await navigator.clipboard.writeText(copy);
    text('directions-status', '已复制建议。');
  } catch {
    text('directions-status', '剪贴板不可用，可以选中建议文本复制。');
  }
});
byId('open-work').addEventListener('click', async event => {
  const bridge = window.__TAURI_INTERNALS__;
  if (!bridge?.invoke) return;
  const url = event.currentTarget.href;
  event.preventDefault();
  try {
    await bridge.invoke('open_external_url', {url});
  } catch {
    window.open(url, '_blank', 'noopener,noreferrer');
  }
});
