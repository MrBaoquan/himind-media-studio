export type StoryboardOrderIssue = {
  shotIndex: number;
  shotID: string;
  beatID: string;
  expectedBeatID: string;
  message: string;
};

export type StoryboardOrderAudit = {
  state: 'ready' | 'mismatch' | 'unknown';
  expectedBeatIDs: string[];
  actualBeatIDs: string[];
  firstIssue: StoryboardOrderIssue | null;
  message: string;
};

export function auditStoryboardOrder(
  beats: Array<Record<string, any>>,
  shots: Array<Record<string, any>>,
): StoryboardOrderAudit {
  const expected = beats.map((beat) => String(beat?.id || '')).filter(Boolean);
  const actual = shots.map((shot) => String(shot?.beat_id || '')).filter(Boolean);
  if (!expected.length || !actual.length || actual.length < expected.length) {
    return {state: 'unknown', expectedBeatIDs: expected, actualBeatIDs: actual, firstIssue: null, message: '分镜或脚本节拍不足，暂时无法判断顺序。'};
  }
  const expectedSet = new Set(expected);
  for (let index = 0; index < Math.min(expected.length, actual.length); index += 1) {
    if (actual[index] === expected[index]) continue;
    const shot = shots[index] || {};
    return {
      state: 'mismatch',
      expectedBeatIDs: expected,
      actualBeatIDs: actual,
      firstIssue: {
        shotIndex: index,
        shotID: String(shot.id || ''),
        beatID: actual[index],
        expectedBeatID: expected[index],
        message: `第 ${index + 1} 个镜头对应当前脚本第 ${index + 1} 拍，但实际关联 ${actual[index]}；按镜头数组顺序继续审片会与故事顺序不一致。`,
      },
      message: '分镜顺序与脚本节拍不一致，请先核对镜头排序。',
    };
  }
  if (actual.some((beatID) => !expectedSet.has(beatID))) {
    return {state: 'mismatch', expectedBeatIDs: expected, actualBeatIDs: actual, firstIssue: null, message: '存在不属于当前脚本节拍的分镜关联，请核对。'};
  }
  return {state: 'ready', expectedBeatIDs: expected, actualBeatIDs: actual, firstIssue: null, message: '分镜顺序与脚本节拍一致。'};
}
