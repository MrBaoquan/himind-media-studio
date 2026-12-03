import {useCallback, useEffect, useRef, useState} from 'react';
import {callCapability} from '../api/capability';
import {createMediaLibraryReader, type MediaLibrary} from '../utils/media-library';

const readLibraries = createMediaLibraryReader(() => callCapability('media-library.repository.list', {}));

export function useMediaLibraries(enabled: boolean) {
  const [result, setResult] = useState<{libraries: MediaLibrary[]; state: 'idle' | 'loading' | 'ready' | 'error'; error: string}>({libraries: [], state: 'idle', error: ''});
  const generation = useRef(0);
  const pending = useRef(false);
  const reload = useCallback(() => {
    if (pending.current) return;
    pending.current = true;
    const request = ++generation.current;
    setResult((current) => ({...current, state: 'loading', error: ''}));
    void readLibraries().then((libraries) => {
      if (request === generation.current) setResult({libraries, state: 'ready', error: ''});
    }).catch((error) => {
      if (request === generation.current) setResult((current) => ({...current, state: 'error', error: error instanceof Error ? error.message : String(error)}));
    }).finally(() => { if (request === generation.current) pending.current = false; });
  }, []);
  useEffect(() => {
    if (enabled) reload();
    return () => { ++generation.current; pending.current = false; };
  }, [enabled, reload]);
  return {...result, reload};
}
