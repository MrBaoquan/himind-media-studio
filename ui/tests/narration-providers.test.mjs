import assert from 'node:assert/strict';
import test from 'node:test';
import {availableSpeechProviders} from '../src/features/timeline/narration-providers.ts';

const binding = {capability: 'audio.speech', adapter: 'fish-audio-tts', model: 's3-pro', models: ['s3-pro'], execution_mode: 'sync', eligible: true, health: {state: 'unknown'}};
const fish = {id: 'fish-audio', display_name: 'Fish Audio', has_api_key: true, health: {state: 'unknown'}, media_capabilities: [binding]};

test('configured Fish Audio appears while provider health is untested', () => {
  assert.deepEqual(availableSpeechProviders({providers: [fish]}), [
    {id: 'custom:fish-audio', name: 'Fish Audio', model: 's3-pro', adapter: 'fish-audio-tts'},
  ]);
});

test('missing credentials, rejected routes and unsupported adapters stay out of the list', () => {
  for (const provider of [
    {...fish, has_api_key: false},
    {...fish, media_capabilities: [{...binding, eligible: false, health: {state: 'ready'}}]},
    {...fish, media_capabilities: [{...binding, adapter: 'fish-audio-asr'}]},
  ]) assert.deepEqual(availableSpeechProviders({providers: [provider]}), []);
});
