import assert from 'node:assert/strict';
import test from 'node:test';
import {
  clearPendingShotImage,
  composeShotImagePrompt,
  createOrAttachShotImage,
  makePendingShotImage,
  normalizeShotImageResult,
  pendingShotImageMatchesRequest,
  pendingShotImageStorageKey,
  readPendingShotImage,
  SHOT_IMAGE_SIZE,
  shotImageRequestFingerprint,
  writePendingShotImage,
} from '../src/utils/shot-image-generation.ts';

function memoryStorage() {
  const values = new Map();
  return {
    getItem: (key) => values.get(key) ?? null,
    setItem: (key, value) => values.set(key, String(value)),
    removeItem: (key) => values.delete(key),
    values,
  };
}

const generation = {
  mode: 'local',
  provider: 'gpt-image',
  service_id: 'image-service',
  model: 'gpt-image-2',
  files: [{
    media_id: 'media-image-1',
    path: 'C:/Agent/media/image-1.png',
    mime_type: 'image/png',
    size_bytes: 2048,
    sha256: 'a'.repeat(64),
    width: 1024,
    height: 1536,
  }],
};

test('normalizes local image results returned directly or through structuredContent', () => {
  assert.deepEqual(normalizeShotImageResult(generation), normalizeShotImageResult({structuredContent: generation}));
  assert.equal(normalizeShotImageResult(generation).file.media_id, 'media-image-1');
  assert.throws(() => normalizeShotImageResult({files: [{media_id: 'missing-path'}]}), /没有返回本机文件路径/);
});

test('request fingerprint changes when the prompt or reference set changes', () => {
  const base = {creativeId: 'creative-1', shotId: 'shot-1', prompt: '麦田黄昏', referenceAssets: ['a.png'], size: '1024x1536'};
  assert.equal(shotImageRequestFingerprint(base), shotImageRequestFingerprint({...base, prompt: ' 麦田黄昏 '}));
  assert.notEqual(shotImageRequestFingerprint(base), shotImageRequestFingerprint({...base, prompt: '麦田晨光'}));
  assert.notEqual(shotImageRequestFingerprint(base), shotImageRequestFingerprint({...base, referenceAssets: ['b.png']}));
  assert.notEqual(shotImageRequestFingerprint(base), shotImageRequestFingerprint({...base, size: '1024x1024'}));
});

test('composes the prompt consistently and rejects a pending result after the shot request changes', () => {
  assert.equal(composeShotImagePrompt('  麦田黄昏  ', ''), '麦田黄昏');
  assert.equal(composeShotImagePrompt('麦田黄昏', ' 电线 '), '麦田黄昏\n避免出现：电线');
  const referenceAssets = ['asset-a'];
  const request = {
    creativeId: 'creative-1', shotId: 'shot-1', prompt: '麦田黄昏', negativePrompt: '电线',
    referenceAssets, size: SHOT_IMAGE_SIZE,
  };
  const fingerprint = shotImageRequestFingerprint({
    creativeId: request.creativeId, shotId: request.shotId,
    prompt: composeShotImagePrompt(request.prompt, request.negativePrompt),
    referenceAssets, size: request.size,
  });
  const pending = makePendingShotImage({
    workspaceRoot: 'C:/workspace', creativeId: request.creativeId, shotId: request.shotId,
    requestFingerprint: fingerprint, prompt: composeShotImagePrompt(request.prompt, request.negativePrompt),
    referenceAssets, result: generation,
  });

  assert.equal(pendingShotImageMatchesRequest(pending, request), true);
  assert.equal(pendingShotImageMatchesRequest(pending, {...request, prompt: '麦田晨光'}), false);
  assert.equal(pendingShotImageMatchesRequest(pending, {...request, negativePrompt: ''}), false);
  assert.equal(pendingShotImageMatchesRequest(pending, {...request, referenceAssets: ['asset-b']}), false);
});

test('a generated result survives reload and remains scoped to its workspace, creative, and shot', () => {
  const storage = memoryStorage();
  const pending = makePendingShotImage({
    workspaceRoot: 'C:/workspace',
    creativeId: 'creative-1',
    shotId: 'shot-1',
    requestFingerprint: 'f00d1234',
    prompt: '麦田黄昏',
    referenceAssets: [],
    result: generation,
    generatedAt: '2026-10-30T00:00:00.000Z',
  });

  assert.equal(writePendingShotImage(storage, pending), true);
  assert.equal(readPendingShotImage(storage, 'C:/workspace', 'creative-1', 'shot-1')?.result.file.path, generation.files[0].path);
  assert.equal(readPendingShotImage(storage, 'C:/other', 'creative-1', 'shot-1'), null);
  assert.equal(readPendingShotImage(storage, 'C:/workspace', 'creative-1', 'shot-2'), null);
  assert.equal(storage.values.has(pendingShotImageStorageKey('C:/workspace', 'creative-1', 'shot-1')), true);
});

test('clearing a pending result requires the same generation identity', () => {
  const storage = memoryStorage();
  const pending = makePendingShotImage({
    workspaceRoot: 'C:/workspace', creativeId: 'creative-1', shotId: 'shot-1',
    requestFingerprint: 'f00d1234', prompt: '麦田黄昏', referenceAssets: [], result: generation,
  });
  const newer = {...pending, request_fingerprint: 'beef5678'};

  writePendingShotImage(storage, newer);
  assert.equal(clearPendingShotImage(storage, pending), false);
  assert.ok(readPendingShotImage(storage, 'C:/workspace', 'creative-1', 'shot-1'));
  assert.equal(clearPendingShotImage(storage, newer), true);
  assert.equal(readPendingShotImage(storage, 'C:/workspace', 'creative-1', 'shot-1'), null);
});

test('retrying a failed archive reuses the generated image without another provider request', async () => {
  const pending = makePendingShotImage({
    workspaceRoot: 'C:/workspace', creativeId: 'creative-1', shotId: 'shot-1',
    requestFingerprint: 'f00d1234', prompt: '麦田黄昏', referenceAssets: [], result: generation,
  });
  let providerCalls = 0;
  let archiveCalls = 0;
  let remembered;
  const create = () => createOrAttachShotImage(null, {
    generate: async () => { providerCalls += 1; return pending; },
    remember: (value) => { remembered = value; },
    attach: async () => { archiveCalls += 1; throw new Error('workspace temporarily unavailable'); },
  });

  const first = await create();
  assert.equal(first.generated, true);
  assert.equal(first.pending.result.file.media_id, 'media-image-1');
  assert.match(first.error.message, /temporarily unavailable/);
  assert.equal(remembered, pending);

  const retry = await createOrAttachShotImage(first.pending, {
    generate: async () => { providerCalls += 1; throw new Error('must not generate again'); },
    remember: () => assert.fail('existing generated output should already be remembered'),
    attach: async () => { archiveCalls += 1; return 'attached'; },
  });
  assert.equal(retry.generated, false);
  assert.equal(retry.attachment, 'attached');
  assert.equal(providerCalls, 1);
  assert.equal(archiveCalls, 2);
});
