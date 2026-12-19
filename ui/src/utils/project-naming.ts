export const PROJECT_NAME_MAX_LENGTH = 16;

export function normalizeProjectName(value: string) {
  return value.trim().replace(/\s+/gu, ' ');
}

export function projectNameError(value: string) {
  const name = normalizeProjectName(value);
  if (!name) return '请输入项目名称';
  if (Array.from(name).length > PROJECT_NAME_MAX_LENGTH) return '项目名称最多 16 个字符';
  if (/[\u0000-\u001f\u007f-\u009f\\/:*?"<>|]/u.test(name) || name.startsWith('.') || name.endsWith('.')) {
    return '项目名称不能包含文件夹不支持的字符';
  }
  const base = name.split('.', 1)[0].replace(/[ .]+$/u, '').toUpperCase();
  if (['CON', 'PRN', 'AUX', 'NUL', 'CONIN$', 'CONOUT$'].includes(base) || /^(COM|LPT)(?:[1-9]|[¹²³])$/u.test(base)) {
    return '项目名称不能使用 Windows 保留设备名';
  }
  return '';
}

export function projectFolderName(value: string) {
  return projectNameError(value) ? '' : normalizeProjectName(value);
}

