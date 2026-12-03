export type AtelierCanvasImageActionInput = {
  pending: boolean;
  busy: boolean;
  dirty: boolean;
  hasPrompt: boolean;
  hasImage: boolean;
};

export function atelierCanvasImageAction(input: AtelierCanvasImageActionInput) {
  const label = input.busy
    ? '处理中'
    : input.pending
      ? '重试保存'
      : input.hasImage
        ? '生成新版本'
        : '生成图片';

  return {
    label,
    ariaLabel: input.pending ? '重试保存图片' : input.hasImage ? '生成新版本' : '生成图片',
    disabled: input.busy || input.dirty || (!input.pending && !input.hasPrompt),
    title: input.busy
      ? '当前操作完成后可继续'
      : input.dirty
        ? '先保存本节'
        : input.pending
          ? '保存已生成的图片，不会再次请求服务'
          : !input.hasPrompt
          ? '先填写画面描述'
            : input.hasImage
              ? '确认后生成新的图片版本'
              : '确认后生成图片',
  };
}
