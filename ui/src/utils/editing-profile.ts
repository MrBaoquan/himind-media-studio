import type {EditingProfile, ProjectAccountSpace} from '../types';
export function profileFor(account?: ProjectAccountSpace) {
  const p = account?.editing_profile;
  return p && p.account_id === account?.id && p.account === account?.name ? p : undefined;
}
export function editingRules(p?: EditingProfile) {
  if (!p) return '未设置账号剪辑规则';
  const d = p.defaults;
  return [p.style?.selection_name, d.grade?.name, d.text_overlays === false ? '画面无叠字' : '',
    d.flexible_duration ? '时长随动作调整' : d.planning_seconds ? d.planning_seconds + ' 秒' : '',
    d.music].filter(Boolean).join(' · ') || '未设置账号剪辑规则';
}
