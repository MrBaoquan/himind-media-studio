const metricLabels = {
  play: '播放', like: '点赞', comment: '评论', share: '分享',
  collect: '收藏', forward: '转发', completion: '完播',
};
const countFmt = new Intl.NumberFormat('zh-CN');
const digits = value => typeof value === 'string' && /^\d+$/.test(value);
const fmtCount = value => digits(value) ? countFmt.format(BigInt(value)) : String(value || '—');
const workTitle = work => (work?.title || work?.desc || '').trim() || `作品 ${work?.id || ''}`;
const fmtTime = value => value ? String(value).replace('T', ' ').slice(0, 16) : '时间未知';

export function createReview({state, el, button, cap, host, action, render, select, profile}) {
  const local = {
    initialized: false,
    connection: null,
    days: 30,
    snapshot: null,
    activeWorkId: '',
    metric: 'play',
    history: [],
    comments: [],
    commentsStatus: '',
    ideaDraft: '',
    ideaStatus: '',
    busy: '',
    notice: '',
    error: '',
  };

  async function invokeDouyin(suffix, input = {}) {
    if (!host) throw new Error('请从生产 Agent 的内容灵感入口打开。');
    const result = await host('invoke_plugin_view_capability', {
      capabilityId: `media.inspiration.douyin.${suffix}`,
      input,
    });
    if (result?.state === 'error') {
      throw new Error(result.message || '作品复盘操作失败');
    }
    return result;
  }

  async function runLocal(label, fn) {
    if (local.busy) return;
    local.busy = label;
    local.error = '';
    local.notice = '';
    render();
    try { await fn(); }
    catch (err) { local.error = err instanceof Error ? err.message : String(err); }
    finally { local.busy = ''; render(); }
  }

  function availableMetrics() {
    const works = local.snapshot?.works || [];
    const seen = new Set();
    for (const w of works) {
      for (const [k, v] of Object.entries(w.metrics || {})) {
        if (digits(v)) seen.add(k);
      }
    }
    return Object.keys(metricLabels).filter(k => seen.has(k));
  }

  async function loadSnapshot() {
    if (local.connection?.state !== 'connected' || !local.connection?.account_key) {
      local.snapshot = null;
      return;
    }
    const snap = await invokeDouyin('work.snapshot', {
      account_key: local.connection.account_key,
      days: local.days,
    });
    local.snapshot = snap?.state === 'ready' ? snap : null;
    const works = local.snapshot?.works || [];
    if (!works.some(w => w.id === local.activeWorkId)) {
      local.activeWorkId = works[0]?.id || '';
      local.history = [];
      local.comments = [];
      local.commentsStatus = '';
      local.ideaDraft = '';
      local.ideaStatus = '';
    }
    const fields = availableMetrics();
    if (fields.length && !fields.includes(local.metric)) local.metric = fields[0];
    if (local.activeWorkId) await loadHistory(local.activeWorkId);
  }

  async function loadHistory(workId) {
    if (!local.connection?.account_key || !workId) return;
    try {
      const res = await invokeDouyin('work.history', {
        account_key: local.connection.account_key,
        work_id: workId,
      });
      local.history = res?.items || [];
    } catch {
      local.history = [];
    }
  }

  async function checkConnection() {
    local.connection = await invokeDouyin('connection.status', {});
    await loadSnapshot();
  }

  async function enter() {
    if (local.initialized && local.connection) return;
    local.initialized = true;
    await runLocal('正在检查抖音连接', checkConnection);
  }

  async function syncWorks(resume = false) {
    if (!local.connection?.account_key) return;
    const res = await invokeDouyin('work.sync', {
      account_key: local.connection.account_key,
      days: local.days,
      resume,
    });
    local.snapshot = res?.state === 'ready' ? res : local.snapshot;
    const works = local.snapshot?.works || [];
    if (!works.some(w => w.id === local.activeWorkId)) local.activeWorkId = works[0]?.id || '';
    const fields = availableMetrics();
    if (fields.length && !fields.includes(local.metric)) local.metric = fields[0];
    if (local.activeWorkId) await loadHistory(local.activeWorkId);
    local.notice = `已同步 ${works.length} 条抖音作品快照。`;
  }

  async function loadComments(work) {
    if (!local.connection?.account_key || !work?.id) return;
    local.commentsStatus = '正在读取评论…';
    render();
    const res = await invokeDouyin('comment.list', {
      account_key: local.connection.account_key,
      work_id: work.id,
    });
    local.comments = res?.items || [];
    local.commentsStatus = local.comments.length ? `已读取 ${local.comments.length} 条评论样本` : '暂无可读取的公开评论';
  }

  async function generateNextIdea(work) {
    if (!work) return;
    local.ideaStatus = '正在结合作品表现与评论生成下一条选题…';
    render();
    const metricSummary = Object.entries(work.metrics || {})
      .map(([k, v]) => `${metricLabels[k] || k}: ${fmtCount(v)}`)
      .join('，');
    const commentLines = local.comments.slice(0, 8).map((c, idx) => `${idx + 1}. ${c.text || c.content || ''}`).join('\n');
    const prompt = [
      '你是自媒体短视频选题编辑。请基于以下已发布抖音作品的表现和评论证据，给出 1 条可执行的下一条选题建议（包含：主标题、副标题、切入角度、开场前 3 秒钩子、需要核实的事实）：',
      `作品标题：${workTitle(work)}`,
      `发布时间：${fmtTime(work.published_at || work.create_time)}`,
      `作品指标：${metricSummary || '暂无指标'}`,
      commentLines ? `评论样本：\n${commentLines}` : '评论样本：暂无',
    ].join('\n');
    const res = await host('invoke_plugin_view_capability', {
      capabilityId: 'media.text.generate',
      input: {prompt},
    });
    local.ideaDraft = (res?.text || res?.content || res?.output || '').trim();
    local.ideaStatus = local.ideaDraft ? '已生成下一条选题草稿，可直接采用到创作台。' : '未返回有效文案，请检查本机对话模型配置。';
  }

  async function adoptToWorkbench(work) {
    if (!work) return;
    const activeProfile = profile();
    const title = workTitle(work);
    const seedTitle = local.ideaDraft
      ? (local.ideaDraft.split(/\r?\n/).find(line => line.trim()) || title).replace(/^[#*\-\d.\s：:]+/, '').slice(0, 36)
      : `复盘续作：${title.slice(0, 26)}`;
    const adoptionId = `douyin-review-${work.id}-${Date.now()}`;
    const receipt = await cap('media.workbench.creative.import-seed', {
      adoption_id: adoptionId,
      idea_seed: {
        title: seedTitle,
        angle: local.ideaDraft || `基于抖音作品《${title}》的数据与评论复盘延伸下一条选题。`,
        creative_path: activeProfile?.creative_path || 'short_montage',
        duration_seconds: activeProfile?.duration_seconds || 30,
        copy_main: seedTitle,
        copy_sub: `源自抖音作品《${title.slice(0, 24)}》复盘`,
        source_refs: work.share_url ? [{title, url: work.share_url}] : [],
      },
    });
    local.notice = `已将复盘选题采用到创作稿 ${receipt?.creative_id || ''}。`;
  }

  function renderConnectionBanner() {
    const conn = local.connection;
    if (!conn) return el('section', {class: 'panel empty'}, [el('h2', {}, '正在检查抖音复盘连接'), el('p', {class: 'muted'}, '仅在需要复盘自有抖音作品时使用，不影响每日灵感与热点探索。')]);
    if (conn.state === 'cli_missing') {
      return el('section', {class: 'panel empty'}, [
        el('h2', {}, '尚未安装抖音开放 CLI（可选）'),
        el('p', {class: 'muted'}, '作品复盘功能依赖官方 douyin-open-cli；未安装时可继续使用「今日灵感」和「热点」。'),
        el('div', {class: 'row'}, [
          button('查看官方安装指南 ↗', () => void host('open_external_url', {url: 'https://lf-aihub.douyinpic.com/obj/developer/douyin-open-cli/douyin-open-cli-installation-guide.md'}), 'link'),
          button('重新检测', () => void runLocal('正在重新检测', checkConnection), 'primary'),
        ]),
      ]);
    }
    if (conn.state !== 'connected') {
      return el('section', {class: 'panel empty'}, [
        el('h2', {}, '连接自有抖音账号'),
        el('p', {class: 'muted'}, conn.message || '扫码授权后即可同步自有作品数据、查看评论证据，并将复盘选题直接送入创作台。'),
        el('div', {class: 'row'}, [
          button('开始扫码连接', () => void runLocal('正在启动扫码登录', async () => {
            local.connection = await invokeDouyin('connection.begin', {});
            local.notice = local.connection?.message || '请在弹出的登录流程中扫码确认，然后点击「检查连接」。';
          }), 'primary'),
          button('检查连接结果', () => void runLocal('正在核对扫码结果', async () => {
            local.connection = await invokeDouyin('connection.complete', {});
            await loadSnapshot();
          })),
        ]),
      ]);
    }
    return null;
  }

  function page() {
    const gate = renderConnectionBanner();
    if (gate) {
      return el('div', {class: 'stack'}, [
        local.error ? el('div', {class: 'message error', role: 'alert'}, local.error) : null,
        local.notice ? el('div', {class: 'message', role: 'status'}, local.notice) : null,
        gate,
      ]);
    }
    const works = local.snapshot?.works || [];
    const fields = availableMetrics();
    const active = works.find(w => w.id === local.activeWorkId) || works[0] || null;

    return el('div', {class: 'stack'}, [
      local.error ? el('div', {class: 'message error', role: 'alert'}, local.error) : null,
      local.notice ? el('div', {class: 'message', role: 'status'}, local.notice) : null,
      el('div', {class: 'row between toolbar'}, [
        el('div', {class: 'row'}, [
          el('h2', {}, '抖音作品复盘'),
          el('span', {class: 'meta'}, `${local.connection?.nickname || '已连接账号'} · ${works.length} 条作品`),
        ]),
        el('div', {class: 'row toolbar-actions'}, [
          select('review_days', String(local.days), [
            {value: '0', label: '全部作品'},
            {value: '7', label: '近 7 天'},
            {value: '30', label: '近 30 天'},
            {value: '90', label: '近 90 天'},
          ], e => {
            local.days = Number(e.target.value);
            void runLocal('正在读取快照', loadSnapshot);
          }),
          fields.length ? select('review_metric', local.metric, fields.map(k => ({value: k, label: metricLabels[k] || k})), e => {
            local.metric = e.target.value;
            render();
          }) : null,
          button(local.busy || '同步作品', () => void runLocal('正在同步抖音作品', () => syncWorks(false)), 'primary', Boolean(local.busy)),
        ]),
      ]),
      !works.length
        ? el('section', {class: 'panel empty'}, [
            el('h2', {}, '当前时间范围暂无已同步作品'),
            el('p', {class: 'muted'}, '点击右上角「同步作品」读取自有抖音作品快照与指标。'),
          ])
        : el('div', {class: 'workspace'}, [
            el('aside', {class: 'idea-list', 'aria-label': '已同步抖音作品'}, works.map(work => el('button', {
              type: 'button',
              'aria-pressed': work.id === active?.id,
              onclick: () => {
                local.activeWorkId = work.id;
                local.comments = [];
                local.commentsStatus = '';
                local.ideaDraft = '';
                local.ideaStatus = '';
                void runLocal('正在读取历史记录', () => loadHistory(work.id));
              },
            }, [
              el('strong', {}, workTitle(work)),
              el('span', {class: 'meta'}, `${fmtTime(work.published_at || work.create_time)} · ${metricLabels[local.metric] || local.metric} ${fmtCount(work.metrics?.[local.metric])}`),
            ]))),
            active ? el('article', {class: 'panel detail'}, [
              el('div', {class: 'detail-heading'}, [
                el('div', {class: 'row between'}, [
                  el('span', {class: 'meta'}, `发布于 ${fmtTime(active.published_at || active.create_time)}`),
                  active.share_url ? button('在抖音查看 ↗', () => void host('open_external_url', {url: active.share_url}), 'link') : null,
                ]),
                el('h2', {}, workTitle(active)),
              ]),
              el('div', {class: 'detail-body stack'}, [
                el('div', {class: 'row'}, Object.entries(active.metrics || {}).map(([k, v]) => el('span', {class: 'badge'}, `${metricLabels[k] || k} ${fmtCount(v)}`))),
                local.history.length ? el('details', {class: 'detail-section'}, [
                  el('summary', {}, `历史观测快照（${local.history.length} 次）`),
                  el('ul', {}, local.history.slice(0, 8).map(item => el('li', {}, `${fmtTime(item.observed_at)} · ${Object.entries(item.metrics || {}).map(([k, v]) => `${metricLabels[k] || k} ${fmtCount(v)}`).join(' / ')}`))),
                ]) : null,
                el('section', {class: 'stack divider'}, [
                  el('div', {class: 'row between'}, [
                    el('h3', {}, '评论证据'),
                    button('读取评论', () => void runLocal('正在读取评论', () => loadComments(active)), '', Boolean(local.busy)),
                  ]),
                  local.commentsStatus ? el('p', {class: 'meta'}, local.commentsStatus) : null,
                  local.comments.length ? el('ol', {}, local.comments.slice(0, 15).map(c => el('li', {}, c.text || c.content || ''))) : null,
                ]),
                el('section', {class: 'stack divider'}, [
                  el('div', {class: 'row between'}, [
                    el('h3', {}, '下一条选题'),
                    button('生成复盘选题', () => void runLocal('正在生成选题', () => generateNextIdea(active)), '', Boolean(local.busy)),
                  ]),
                  local.ideaStatus ? el('p', {class: 'meta'}, local.ideaStatus) : null,
                  local.ideaDraft ? el('pre', {class: 'muted', style: 'white-space:pre-wrap;margin:0;font-family:inherit;'}, local.ideaDraft) : null,
                ]),
              ]),
              el('div', {class: 'row actions'}, [
                button('采用到创作台', () => void runLocal('正在采用到创作台', () => adoptToWorkbench(active)), 'primary', Boolean(local.busy)),
                local.ideaDraft ? button('复制草稿', async () => {
                  try { await navigator.clipboard.writeText(local.ideaDraft); local.notice = '已复制选题草稿。'; render(); } catch {}
                }) : null,
              ]),
            ]) : null,
          ]),
    ]);
  }

  return {enter, page};
}
