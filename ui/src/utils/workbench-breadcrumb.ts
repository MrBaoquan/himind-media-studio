export type CreativeBreadcrumb = {
  id: string;
  title: string;
  revision: number;
  projectId?: string;
};

export type WorkbenchBreadcrumbContext = {
  label: string;
  revision?: number;
  kind: 'creative' | 'project';
};

export function workbenchBreadcrumbContext(
  creativeOpen: boolean,
  projectName: string,
  creative: CreativeBreadcrumb | null,
): WorkbenchBreadcrumbContext | null {
  if (creativeOpen) {
    return {
      kind: 'creative',
      label: creative?.title.trim() || '创作稿',
      revision: creative && Number(creative.revision) > 0 ? Number(creative.revision) : undefined,
    };
  }
  return projectName.trim() ? {kind: 'project', label: projectName.trim()} : null;
}

