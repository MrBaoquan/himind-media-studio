export type CanvasCommandTarget = 'canvas' | 'node' | 'edge';
export type CanvasCommandSection = 'create' | 'edit' | 'layout' | 'connect' | 'view' | 'danger';
export type CanvasCommandID =
  | 'create.note'
  | 'create.frame'
  | 'create.folder'
  | 'create.generator'
  | 'create.operation'
  | 'create.workflow'
  | 'create.scene'
  | 'create.shot'
  | 'create.anchor'
  | 'create.character'
  | 'edit.copy'
  | 'edit.duplicate'
  | 'edit.lock'
  | 'edit.unlock'
  | 'edit.paste'
  | 'edit.delete-node'
  | 'layout.align-left'
  | 'layout.align-center'
  | 'layout.align-right'
  | 'layout.align-top'
  | 'layout.align-middle'
  | 'layout.align-bottom'
  | 'layout.distribute-horizontal'
  | 'layout.distribute-vertical'
  | 'layout.frame'
  | 'layout.folder'
  | 'layout.auto'
  | 'connect.start'
  | 'generate.downstream'
  | 'character.open'
  | 'edge.delete'
  | 'view.fit'
  | 'view.select-all'
  | `create.extension.${string}`;

export type CanvasCommandContext = {
  canCreateDomain: boolean;
  canDeleteNode: boolean;
  canDeleteEdge: boolean;
  canPaste: boolean;
  canSelectAll: boolean;
  canDuplicateNode: boolean;
  canGenerateDownstream: boolean;
  canOpenCharacter: boolean;
  canAlignNodes: boolean;
  canDistributeNodes: boolean;
  canGroupNodes: boolean;
  canAutoLayoutNodes: boolean;
  nodeLocked: boolean;
};

export type CanvasCommandDefinition = {
  id: CanvasCommandID;
  label: string;
  description?: string;
  section: CanvasCommandSection;
  targets: CanvasCommandTarget[];
  shortcut?: string;
  danger?: boolean;
  available: (context: CanvasCommandContext) => boolean;
};

const ADVANCED_CANVAS_COMMANDS = new Set<CanvasCommandID>([
  'create.generator',
  'create.operation',
  'create.workflow',
  'layout.align-left',
  'layout.align-center',
  'layout.align-right',
  'layout.align-top',
  'layout.align-middle',
  'layout.align-bottom',
  'layout.distribute-horizontal',
  'layout.distribute-vertical',
  'layout.folder',
  'layout.auto',
  'connect.start',
  'generate.downstream',
]);
const always = () => true;

export const CANVAS_COMMANDS: CanvasCommandDefinition[] = [
  {id: 'create.note', label: '添加备注', section: 'create', targets: ['canvas'], available: always},
  {id: 'create.frame', label: '新建画框', section: 'create', targets: ['canvas'], available: always},
  {id: 'create.folder', label: '新建文件夹', section: 'create', targets: ['canvas'], available: always},
  {id: 'create.generator', label: '添加生成节点', section: 'create', targets: ['canvas'], available: always},
  {id: 'create.operation', label: '添加处理节点', section: 'create', targets: ['canvas'], available: always},
  {id: 'create.workflow', label: '添加工作流节点', section: 'create', targets: ['canvas'], available: always},
  {id: 'create.scene', label: '添加场景', section: 'create', targets: ['canvas'], available: (ctx) => ctx.canCreateDomain},
  {id: 'create.shot', label: '添加镜头', section: 'create', targets: ['canvas'], available: (ctx) => ctx.canCreateDomain},
  {id: 'create.anchor', label: '添加资产锚点', section: 'create', targets: ['canvas'], available: (ctx) => ctx.canCreateDomain},
  {id: 'create.character', label: '添加角色', description: '打开角色库并选择角色版本带入画布', section: 'create', targets: ['canvas'], available: (ctx) => ctx.canCreateDomain},
  {id: 'edit.copy', label: '复制所选', section: 'edit', targets: ['node'], shortcut: 'Ctrl+C', available: always},
  {id: 'edit.duplicate', label: '创建副本', section: 'edit', targets: ['node'], shortcut: 'Ctrl+D', available: (ctx) => ctx.canDuplicateNode},
  {id: 'edit.lock', label: '锁定节点', section: 'edit', targets: ['node'], available: (ctx) => !ctx.nodeLocked},
  {id: 'edit.unlock', label: '解除锁定', section: 'edit', targets: ['node'], available: (ctx) => ctx.nodeLocked},
  {id: 'edit.paste', label: '粘贴到这里', section: 'edit', targets: ['canvas'], shortcut: 'Ctrl+V', available: (ctx) => ctx.canPaste},
  {id: 'edit.delete-node', label: '删除所选本地节点', section: 'danger', targets: ['node'], danger: true, available: (ctx) => ctx.canDeleteNode},
  {id: 'layout.align-left', label: '左对齐', section: 'layout', targets: ['node'], available: (ctx) => ctx.canAlignNodes},
  {id: 'layout.align-center', label: '水平居中', section: 'layout', targets: ['node'], available: (ctx) => ctx.canAlignNodes},
  {id: 'layout.align-right', label: '右对齐', section: 'layout', targets: ['node'], available: (ctx) => ctx.canAlignNodes},
  {id: 'layout.align-top', label: '顶部对齐', section: 'layout', targets: ['node'], available: (ctx) => ctx.canAlignNodes},
  {id: 'layout.align-middle', label: '垂直居中', section: 'layout', targets: ['node'], available: (ctx) => ctx.canAlignNodes},
  {id: 'layout.align-bottom', label: '底部对齐', section: 'layout', targets: ['node'], available: (ctx) => ctx.canAlignNodes},
  {id: 'layout.distribute-horizontal', label: '水平等距', section: 'layout', targets: ['node'], available: (ctx) => ctx.canDistributeNodes},
  {id: 'layout.distribute-vertical', label: '垂直等距', section: 'layout', targets: ['node'], available: (ctx) => ctx.canDistributeNodes},
  {id: 'layout.frame', label: '整理为画框', section: 'layout', targets: ['node'], available: (ctx) => ctx.canGroupNodes},
  {id: 'layout.folder', label: '整理为文件夹', section: 'layout', targets: ['node'], available: (ctx) => ctx.canGroupNodes},
  {id: 'layout.auto', label: '自动整理画布', section: 'layout', targets: ['node'], available: (ctx) => ctx.canAutoLayoutNodes},
  {id: 'connect.start', label: '从此节点开始连线', section: 'connect', targets: ['node'], available: always},
  {id: 'generate.downstream', label: '创建生成下游节点', section: 'connect', targets: ['node'], available: (ctx) => ctx.canGenerateDownstream},
  {id: 'character.open', label: '打开角色四视图', description: '在画布侧边检查四视图、QA、版本与局部重生成', section: 'edit', targets: ['node'], available: (ctx) => ctx.canOpenCharacter},
  {id: 'edge.delete', label: '删除连线', section: 'danger', targets: ['edge'], danger: true, available: (ctx) => ctx.canDeleteEdge},
  {id: 'view.fit', label: '适应视图', section: 'view', targets: ['canvas'], available: always},
  {id: 'view.select-all', label: '全选节点', section: 'view', targets: ['canvas'], shortcut: 'Ctrl+A', available: (ctx) => ctx.canSelectAll},
];

export function filterCanvasContributionCommands(
  commands: CanvasCommandDefinition[],
  target: CanvasCommandTarget,
  query = '',
  options: {includeAdvanced?: boolean} = {},
): CanvasCommandDefinition[] {
  if (options.includeAdvanced === false) return [];
  const needle = query.trim().toLowerCase();
  return commands.filter((command) => {
    if (!command.targets.includes(target) || !command.available({} as CanvasCommandContext)) return false;
    if (!needle) return true;
    return command.label.toLowerCase().includes(needle)
      || (command.description || '').toLowerCase().includes(needle)
      || command.id.toLowerCase().includes(needle);
  });
}
export function filterCanvasCommands(target: CanvasCommandTarget, context: CanvasCommandContext, query = '', options: {includeAdvanced?: boolean} = {}): CanvasCommandDefinition[] {
  const needle = query.trim().toLowerCase();
  const includeAdvanced = options.includeAdvanced !== false;
  return CANVAS_COMMANDS.filter((command) => {
    if (!command.targets.includes(target) || !command.available(context)) return false;
    if (!includeAdvanced && ADVANCED_CANVAS_COMMANDS.has(command.id)) return false;
    if (!needle) return true;
    return command.label.toLowerCase().includes(needle) || command.id.toLowerCase().includes(needle);
  });
}

export const CANVAS_COMMAND_SECTIONS: Array<{id: CanvasCommandSection; label: string}> = [
  {id: 'create', label: '创建'},
  {id: 'edit', label: '编辑'},
  {id: 'layout', label: '排列'},
  {id: 'connect', label: '连线'},
  {id: 'danger', label: '删除'},
  {id: 'view', label: '视图'},
];


