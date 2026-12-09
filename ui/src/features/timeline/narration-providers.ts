import type {ProviderCatalog} from './transcription';

export function fishVoiceId(input: string): string {
  const value = input.trim();
  if (/^[a-f\d]{32}$/i.test(value)) return value.toLowerCase();
  try {
    const url = new URL(value);
    if (url.origin === 'https://fish.audio') return url.pathname.match(/^\/(?:[\w-]+\/)?m\/([a-f\d]{32})\/?$/i)?.[1].toLowerCase() ?? '';
  } catch { /* Accept a plain ID as well as the official voice page. */ }
  return '';
}

export function availableSpeechProviders(catalog: ProviderCatalog) {
  return (catalog.providers ?? []).flatMap(provider => (provider.media_capabilities ?? []).flatMap(binding => {
    const adapter = binding.adapter;
    if (binding.capability !== 'audio.speech' || binding.execution_mode !== 'sync' || (adapter !== 'fish-audio-tts' && adapter !== 'openai-speech')) return [];
    // Eligible describes configured local routes. Health can remain unknown even after synthesis succeeds.
    const eligible = binding.eligible ?? (provider.health?.state === 'ready' && binding.health?.state === 'ready');
    if (!eligible || provider.has_api_key === false) return [];
    return [...new Set([binding.model, ...(binding.models ?? [])])].filter((model): model is string => Boolean(model)).map(model => ({
      id: `custom:${provider.id}`, name: provider.display_name || provider.id, model, adapter,
    }));
  }));
}
