import assert from 'node:assert/strict';
import test from 'node:test';
import {friendlyError} from '../src/utils/userFacing.ts';

test('capacity failures use a product-language retry message', () => {
  assert.equal(friendlyError('plugin invocation limit reached'), '本机服务繁忙，刚才的操作没有完成。请稍后重试。');
  assert.equal(friendlyError('Error: plugin invocation limit reached'), '本机服务繁忙，刚才的操作没有完成。请稍后重试。');
  assert.equal(friendlyError('database is locked'), '本机服务正在准备数据，刚才的操作没有完成。请重试。');
});

test('ordinary product messages remain unchanged', () => {
  assert.equal(friendlyError('来源记录已更新，请重新读取'), '来源记录已更新，请重新读取');
});

test('wrapped frame verification failures preserve the actionable recovery message', () => {
  for (const message of [
    '请选择序列范围内的帧。',
    '已有画面正在生成，请稍后重试。',
    '当前帧超出导出画面范围；请检查片段空隙与转场后的成片长度。',
    '当前帧没有生成画面，请检查序列与媒体长度。',
    '当前帧生成超过45秒，请减少效果或缩短工程后重试。',
    '没有可用字体，请安装微软雅黑、黑体或宋体后重试。',
  ]) {
    assert.equal(friendlyError(`plugin:com.himind.media-workbench capability:media.workbench.timeline.frame jsonrpc error -32602: ${message}`), message);
  }
  assert.equal(friendlyError('plugin:com.himind.media-workbench 当前帧生成失败：[ffmpeg] C:/private/media.mp4'), '当前帧生成失败，请检查素材能否打开，或减少效果后重试。');
});

test('wrapped series conflicts explain preservation instead of suggesting a blind retry', () => {
  assert.equal(friendlyError('plugin:com.himind.media-workbench capability failed: 系列已在其他位置更新。当前修改仍保留，请下载本机草稿后重新打开系列核对。'), '系列已有较新版本，本次未保存。请下载当前草稿，重新打开系列后核对合并。');
});

test('SRT export validation explains a repair through raw and wrapped gateway errors', () => {
  const cases = [
    ['subtitle text contains a blank line that SRT cannot preserve; remove the blank line and retry', '字幕中有空行，SRT 无法保留。请删除空行后重新导出。'],
    ['timeline has no exportable subtitle cues', '没有可导出的字幕。请添加字幕或显示字幕轨道后重新导出。'],
    ['SRT export is limited to 2000 subtitle cues', '字幕超过 2000 条，请减少字幕条数后重新导出。'],
    ['SRT export cannot exceed 2 MiB', '字幕文件超过 2 MiB，请缩短字幕内容后重新导出。'],
    ['timeline contains an invalid subtitle time range', '字幕时间范围无效，请检查字幕的开始和结束时间后重新导出。'],
  ];
  for (const [raw, expected] of cases) {
    assert.equal(friendlyError(raw), expected);
    assert.equal(friendlyError(`plugin:com.himind.media-workbench capability:media.workbench.timeline.subtitle.export jsonrpc error -32602: ${raw}`), expected);
  }
  assert.equal(friendlyError('plugin:com.himind.media-workbench capability failed: unrecognized error'), '操作没有完成，请刷新后重试。');
});
