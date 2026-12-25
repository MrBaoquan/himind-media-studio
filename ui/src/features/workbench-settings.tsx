import {editingRules, profileFor} from '../utils/editing-profile';
import {useEffect, useLayoutEffect, useRef, useState} from 'react';
import {Folder, FolderOpen, Image as ImageIcon, Plus, SlidersHorizontal, Users} from 'lucide-react';
import {callCapability, hostInvoke} from '../api/capability';
import {UserError} from '../components/ui';
import type {ProjectAccountSpace, ProjectCoverReference, ProjectFolder, ProjectList} from '../types';
import {coverTemplateKey, coverTemplateLabel, coverTemplateReference, matchesCoverTemplatePin, selectableCoverTemplates, type CoverTemplate} from '../utils/cover-template';
import {ProjectModal} from './project-library';

type SettingsTab = 'accounts' | 'library' | 'delivery';
const tabs: {id: SettingsTab; label: string}[] = [
  {id: 'accounts', label: '账号与专辑'},
  {id: 'library', label: '项目库'},
  {id: 'delivery', label: '交付'},
];

export function coverReferenceLabel(ref?: ProjectCoverReference, templates: CoverTemplate[] = []) {
  if (!ref) return '未设置';
  const found = templates.find(template =>
    template.id === ref.template_id && template.pack_version === ref.pack_version &&
    template.style_id === ref.style_id && matchesCoverTemplatePin(template, ref));
  if (found) return coverTemplateLabel(found);
  const name = templates.find(t => t.id === ref.template_id && t.pack_id === ref.pack_id && t.style_id === ref.style_id);
  const label = name ? coverTemplateLabel(name) : ref.pack_id || ref.template_id;
  return label + (ref.pack_version ? ' · 固定 v' + ref.pack_version : '');
}

export function WorkbenchSettings({root, systemRoot, accounts, initialAccount, initialAlbum, createAccount, onSaved, onRootChange, onClose}: {
  root: string;
  systemRoot: string;
  accounts: ProjectAccountSpace[];
  initialAccount: string;
  initialAlbum: string;
  createAccount: boolean;
  onSaved: (accounts: ProjectAccountSpace[]) => void;
  onRootChange: (root: string) => Promise<void>;
  onClose: () => void;
}) {
  const startingAccount = accounts.find(item => item.id === initialAccount) || accounts[0];
  const startingAlbum = startingAccount?.albums.find(item => item.id === initialAlbum);
  const [tab, setTab] = useState<SettingsTab>('accounts');
  const [accountId, setAccountId] = useState(startingAccount?.id || '');
  const [albumId, setAlbumId] = useState(startingAlbum?.id || '');
  const [kind, setKind] = useState<'account' | 'album'>(!createAccount && startingAlbum ? 'album' : 'account');
  const [creating, setCreating] = useState(createAccount || !startingAccount);
  const start = createAccount ? undefined : startingAlbum || startingAccount;
  const [name, setName] = useState(start?.name || '');
  const [cover, setCover] = useState<ProjectCoverReference | undefined>(start?.default_cover);
  const [pattern, setPattern] = useState<import('../types').NamingPattern>(startingAccount?.naming_pattern || '');
  const [preset, setPreset] = useState(startingAccount?.default_delivery_preset || '');
  const [templates, setTemplates] = useState<CoverTemplate[]>([]);
  const [presets, setPresets] = useState<{id: string; name: string}[]>([]);
  const [catalogError, setCatalogError] = useState('');
  const [catalogAttempt, setCatalogAttempt] = useState(0);
  const [presetError, setPresetError] = useState('');
  const [presetAttempt, setPresetAttempt] = useState(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [leaveAction, setLeaveAction] = useState<(() => void) | null>(null);
  const resume = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);
  const focusedField = useRef<HTMLElement | null>(null);
  const [horizontal, setHorizontal] = useState(() => window.matchMedia('(max-width: 600px)').matches);
  useEffect(() => {
    const narrow = window.matchMedia('(max-width: 600px)');
    const sync = () => setHorizontal(narrow.matches);
    narrow.addEventListener('change', sync);
    return () => narrow.removeEventListener('change', sync);
  }, []);
  useLayoutEffect(() => {
    if (leaveAction) resume.current?.focus();
  }, [leaveAction]);
  useLayoutEffect(() => {
    if (panel.current) panel.current.scrollTop = 0;
    focusedField.current = null;
  }, [tab, accountId, albumId, creating, kind]);

  function continueEditing() {
    setLeaveAction(null);
    requestAnimationFrame(() => {
      const field = focusedField.current;
      (field?.isConnected ? field : panel.current?.querySelector<HTMLElement>('input:not(:disabled),select:not(:disabled),button:not(:disabled)'))?.focus();
    });
  }
  const [pendingRoot, setPendingRoot] = useState<{root: string; reset: boolean; projects: number; accounts: number} | null>(null);
  const account = accounts.find(item => item.id === accountId);
  const album = account?.albums.find(item => item.id === albumId);
  const savedSpace = kind === 'album' ? album : account;
  const effectiveCover = cover || (kind === 'album' ? account?.default_cover : undefined);
  const spaceDirty = creating ? Boolean(name.trim() || cover) :
    name.trim() !== (savedSpace?.name || '') || JSON.stringify(cover) !== JSON.stringify(savedSpace?.default_cover);
  const deliveryDirty = Boolean(account && (preset !== (account.default_delivery_preset || '') || pattern !== (account.naming_pattern || '')));
  const dirty = tab === 'accounts' ? spaceDirty : tab === 'delivery' ? deliveryDirty : Boolean(pendingRoot);
  const selectedTemplate = cover && templates.find(item => item.id === cover.template_id &&
    item.pack_version === cover.pack_version && item.style_id === cover.style_id && matchesCoverTemplatePin(item, cover));
  const templateOptions = selectableCoverTemplates(templates);
  const displayedCover = selectedTemplate && templateOptions.includes(selectedTemplate) ? coverTemplateKey(selectedTemplate) : cover ? '__pinned__' : '';
  const valid = Boolean(root && (tab === 'accounts' ? name.trim() && (kind === 'account' || account) : tab === 'delivery' ? account : pendingRoot));

  useEffect(() => {
    if (!root) return;
    let active = true;
    setCatalogError('');
    void callCapability<{templates: CoverTemplate[]}>('media.cover.template.list', {workspace_root: root})
      .then(value => {if (active) setTemplates(value.templates || []);})
      .catch(reason => {if (active) setCatalogError(String(reason));});
    return () => { active = false; };
  }, [root, catalogAttempt]);

  useEffect(() => {
    if (tab !== 'delivery') return;
    let active = true;
    setPresetError('');
    void callCapability<{presets: {id: string; name: string}[]}>('media.workbench.delivery.presets', {})
      .then(value => {if (active) setPresets(value.presets || []);})
      .catch(reason => {if (active) setPresetError(String(reason));});
    return () => {active = false;};
  }, [tab, presetAttempt]);

  function selectSpace(nextKind: 'account' | 'album', item?: ProjectFolder) {
    setKind(nextKind);
    setCreating(!item);
    setAlbumId(nextKind === 'album' ? item?.id || '' : '');
    setName(item?.name || '');
    setCover(item?.default_cover);
    setError(''); setMessage('');
  }

  function selectAccount(id: string) {
    const next = accounts.find(item => item.id === id);
    setAccountId(id);
    setPattern(next?.naming_pattern || '');
    setPreset(next?.default_delivery_preset || '');
    selectSpace('account', next);
  }

  async function saveSpace(deliveryOnly = false) {
    if (!root || busy || (deliveryOnly ? !account : !name.trim())) return false;
    setBusy(true); setError(''); setMessage('');
    try {
      const result = await callCapability<{id: string; accounts: ProjectAccountSpace[]}>('media.workbench.project.space.save', {
        workspace_root: root,
        space: deliveryOnly ? {kind: 'account', account_id: account?.id, name: account?.name, default_cover: account?.default_cover || null, default_delivery_preset: preset, naming_pattern: pattern} : {
          kind, name: name.trim(),
          account_id: kind === 'account' && creating ? undefined : accountId,
          album_id: kind === 'album' && !creating ? albumId : undefined,
          default_cover: cover || null,
          default_delivery_preset: kind === 'account' && !creating ? account?.default_delivery_preset || '' : undefined,
        },
      });
      onSaved(result.accounts);
      if (!deliveryOnly) {
        setCreating(false);
        if (kind === 'account') {
          setAccountId(result.id);
          setPattern(result.accounts.find(item => item.id === result.id)?.naming_pattern || '');
          setPreset(result.accounts.find(item => item.id === result.id)?.default_delivery_preset || '');
        } else setAlbumId(result.id);
      }
      setMessage('已保存');
      return true;
    } catch (reason) {setError(String(reason)); return false;}
    finally {setBusy(false);}
  }

  function changeView(action: () => void) {
    if (busy) return;
    if (dirty) setLeaveAction(() => action);
    else action();
  }

  function discard() {
    if (tab === 'accounts') selectSpace(kind, creating ? undefined : savedSpace);
    if (tab === 'delivery') {setPreset(account?.default_delivery_preset || ''); setPattern(account?.naming_pattern || '');}
    if (tab === 'library') setPendingRoot(null);
  }

  async function previewRoot(reset = false) {
    setBusy(true); setError(''); setMessage('');
    try {
      const path = reset ? systemRoot : (await hostInvoke<{path?: string | null}>('pick_workspace_directory')).path;
      if (!path || path === root) return;
      const list = await callCapability<ProjectList>('media.workbench.project.list', {workspace_root: path});
      setPendingRoot({root: list.workspace_root || path, reset, projects: list.total, accounts: list.accounts?.length || 0});
    } catch (reason) {setError(String(reason));}
    finally {setBusy(false);}
  }

  async function applyRoot() {
    if (!pendingRoot || busy) return false;
    setBusy(true); setError(''); setMessage('');
    try {
      await onRootChange(pendingRoot.reset ? '' : pendingRoot.root);
      setPendingRoot(null);
      setAccountId(''); setPattern(''); setPreset(''); selectSpace('account');
      setMessage('已更新项目库位置');
      return true;
    } catch (reason) {setError(String(reason));return false;}
    finally {setBusy(false);}
  }

  async function saveCurrent() {
    return tab === 'library' ? applyRoot() : saveSpace(tab === 'delivery');
  }

  function goToTab(next: SettingsTab) {
    if (next === tab) return;
    changeView(() => {
      setTab(next);setError('');setMessage('');
      requestAnimationFrame(() => document.getElementById('workbench-settings-tab-' + next)?.focus());
    });
  }

  const accountPicker = <label>账号<select className="field" aria-label="设置账号" disabled={busy || !accounts.length} value={accountId} onChange={event => {
    const id = event.target.value;changeView(() => selectAccount(id));
  }}>
    <option value="">请选择账号</option>
    {accounts.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
  </select></label>;

  const sectionName = tab === 'accounts' ? (creating ? (kind === 'account' ? '新建账号' : '新建专辑') :
    (kind === 'account' ? '编辑账号 · ' : '编辑专辑 · ') + (savedSpace?.name || '')) : tab === 'library' ? '项目库位置' : '默认交付规格';
  const saveLabel = tab === 'library' ? '切换项目库' : tab === 'delivery' ? '保存交付设置'
    : (creating ? '创建' : '保存') + (kind === 'account' ? '账号' : '专辑');
  const icons = {accounts: Users, library: Folder, delivery: SlidersHorizontal};

  return <ProjectModal title="创作台设置" className="workbench-settings-modal" busy={busy} onClose={() => leaveAction ? continueEditing() : changeView(onClose)}>
    <div className="workbench-settings-layout" inert={!!leaveAction}>
    <div className="project-library-tabs workbench-settings-navigation" role="tablist" aria-orientation={horizontal ? 'horizontal' : 'vertical'} aria-label="设置分类" onKeyDown={event => {
      if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return;
      event.preventDefault();
      const delta = ['ArrowRight', 'ArrowDown'].includes(event.key) ? 1 : tabs.length - 1;
      const index = event.key === 'Home' ? 0 : event.key === 'End' ? tabs.length - 1 : (tabs.findIndex(item => item.id === tab) + delta) % tabs.length;
      goToTab(tabs[index].id);
    }}>
      {tabs.map(item => { const Icon = icons[item.id]; return <button key={item.id} type="button" role="tab" id={'workbench-settings-tab-' + item.id} aria-controls="workbench-settings-panel" aria-selected={tab === item.id} tabIndex={tab === item.id ? 0 : -1} className="btn btn-ghost" disabled={busy} onClick={() => goToTab(item.id)}><Icon size={16} />{item.label}</button>; })}
    </div>
    <div ref={panel} className="project-library-form workbench-settings-panel" id="workbench-settings-panel" role="tabpanel" aria-labelledby={'workbench-settings-tab-' + tab}
      onFocusCapture={event => {if (event.target.matches('input, select')) focusedField.current = event.target;}}>
      <div className="workbench-settings-heading"><h3>{sectionName}</h3>{tab === 'accounts' && kind === 'album' && account ? <p>{account.name}</p> : null}</div>
      <p className="workbench-settings-scope">{tab === 'library' ? '切换后，项目库将显示所选目录中的账号和项目。'
        : tab === 'delivery' ? (account ? '用于「' + account.name + '」的新项目' : '选择账号后可设置默认交付规格')
        : (kind === 'album' ? '专辑封面优先于账号默认封面。' : '默认封面用于此账号下的新项目。')}</p>
      {tab === 'accounts' ? <>
        <div className="workbench-settings-object">
          {accountPicker}
          <div className="flex flex-wrap gap-2">
            <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => changeView(() => selectSpace('account'))}><Plus size={14} />新建账号</button>
            <button type="button" className="btn btn-ghost" disabled={busy || !account} onClick={() => changeView(() => selectSpace('album'))}><Plus size={14} />新建专辑</button>
          </div>
          {account ? <div className="workbench-settings-spaces" role="group" aria-label="编辑对象">
            <button type="button" className="btn btn-ghost" aria-pressed={!creating && kind === 'account'} disabled={busy} onClick={() => changeView(() => selectSpace('account', account))}><Users size={14} />账号详情</button>
            {account.albums.map(item => <button key={item.id} type="button" className="btn btn-ghost" aria-label={'编辑专辑 · ' + item.name} aria-pressed={!creating && item.id === albumId} disabled={busy} onClick={() => changeView(() => selectSpace('album', item))}><Folder size={14} /><span>{item.name}</span></button>)}
          </div> : null}
        </div>
        <label>{kind === 'account' ? '账号名称' : '专辑名称'}<input className="field" maxLength={60} disabled={busy} value={name} onChange={event => setName(event.target.value)} /></label>
        <label>默认封面<select className="field" value={displayedCover} disabled={busy} onChange={event => {
          const template = templateOptions.find(item => coverTemplateKey(item) === event.target.value);
          if (event.target.value !== '__pinned__') setCover(template ? {...coverTemplateReference(template), template_id: template.id} : undefined);
        }}>
          <option value="">{kind === 'album' ? '继承账号默认封面' : '未设置'}</option>
          {displayedCover === '__pinned__' ? <option value="__pinned__" disabled hidden>{coverReferenceLabel(cover, templates)}</option> : null}
          {templateOptions.map(item => <option key={coverTemplateKey(item)} value={coverTemplateKey(item)}>{coverTemplateLabel(item)}</option>)}
        </select></label>
        {account && !(creating && kind === 'account') && <p className="account-rules">账号规则 · {editingRules(profileFor(account))}</p>}
        {effectiveCover ? <div className="workbench-settings-cover"><ImageIcon size={18} /><span><strong>{coverReferenceLabel(effectiveCover, templates)}</strong>
          <small>{kind === 'album' && !cover ? '继承自 ' + (account?.name || '账号') : '用于新建项目'}</small></span></div> : null}
        {effectiveCover?.pack_id ? <details className="workbench-settings-technical"><summary>模板版本详情</summary><code>{[effectiveCover.pack_id, effectiveCover.style_id, effectiveCover.pack_version].filter(Boolean).join(' · ')}</code></details> : null}
        {catalogError ? <UserError error={catalogError} context="读取封面模板" compact onRetry={() => setCatalogAttempt(value => value + 1)} /> : null}
        {!creating && kind === 'account' && account ? <div className="project-library-meta"><span>交付预设</span><span>{presets.find(item => item.id === account.default_delivery_preset)?.name || (account.default_delivery_preset ? '已设账号预设' : '使用创作台默认')}</span></div> : null}
      </> : null}
      {tab === 'library' ? <>
        <div className="project-library-meta"><span>当前目录</span><code>{root || '尚未读取项目库位置'}</code></div>
        <div className="flex flex-wrap gap-2">
          <button type="button" className="btn" disabled={busy} onClick={() => void previewRoot()}><FolderOpen size={14} />选择项目库目录</button>
          {systemRoot && root !== systemRoot ? <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => void previewRoot(true)}>选择系统默认目录</button> : null}
        </div>
        {pendingRoot ? <div className="workbench-settings-object"><div className="project-library-meta"><span>待切换目录</span><code>{pendingRoot.root}</code></div>
          <p>{pendingRoot.accounts} 个账号 · {pendingRoot.projects} 个项目</p></div> : null}
      </> : null}
      {tab === 'delivery' ? <>
        {accountPicker}
        <label>成片命名规则<select className="field" disabled={!account || busy} value={pattern}
          onChange={event => setPattern(event.target.value as typeof pattern)}>
          <option value="">跟随账号档案</option>
          <option value="title">作品名</option>
          <option value="title_edition">作品名-版本名</option>
          <option value="title_date">作品名-导出日期</option>
        </select></label>
        {account && <p className="project-library-muted" aria-live="polite">示例　{account.name === '艺路繁华' ? '俯卧抓后腿' : account.name === '皖美拾光' ? '合肥的冬日黄昏' : '我的作品'}
          {{title_edition: '-多人展示版', title_date: '-20261219', title: ''}[pattern || account.editing_profile?.defaults.naming_pattern || 'title']}.mp4</p>}
        <p className="project-library-muted">封面沿用视频名并加上「-封面」。版本名为空时省略，未配置的账号默认使用作品名。</p>
        <label>账号默认交付规格<select className="field" disabled={!account || busy} value={preset} onChange={event => setPreset(event.target.value)}>
          <option value="">使用创作台默认</option>
          {preset && !presets.some(item => item.id === preset) ? <option value={preset}>{preset}</option> : null}
          {presets.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
        </select></label>
        {presetError ? <UserError error={presetError} context="读取交付规格" compact onRetry={() => setPresetAttempt(value => value + 1)} /> : null}
        <p className="project-library-muted">外部保存目录由各项目的导出页单独记录。</p>
      </> : null}
      {error && !leaveAction ? <UserError error={error} context="保存设置" compact /> : null}
    </div>
    </div>
    {leaveAction ? <footer className="workbench-settings-footer" aria-label="未保存的设置">
      {error ? <UserError error={error} context="保存设置" compact /> : null}
      <span role="status">{tab === 'accounts' ? kind === 'account' ? '账号' : '专辑' : tab === 'delivery' ? '交付设置' : '项目库位置'}有未保存的修改</span>
      <button ref={resume} type="button" className="btn btn-ghost" disabled={busy} onClick={continueEditing}>继续编辑</button>
      <button type="button" className="btn" disabled={busy} onClick={() => {discard();setLeaveAction(null);leaveAction();}}>放弃修改</button>
      <button type="button" className="btn btn-primary" disabled={busy || !valid} onClick={async () => {if (await saveCurrent()) {setLeaveAction(null);leaveAction();}}}>保存并继续</button>
    </footer> : <footer className="workbench-settings-footer">
      <span role="status">{busy ? '正在处理…' : dirty ? '有未保存的修改' : message}</span>
      <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => changeView(onClose)}>关闭</button>
      <button type="button" className="btn btn-primary" disabled={busy || !dirty || !valid} onClick={() => void saveCurrent()}>{saveLabel}</button>
    </footer>}
  </ProjectModal>;
}
