import { useEffect, useRef, useState } from 'react';

import { fetchJson } from './api';

export type Resource<T> =
  | { state: 'idle' }
  | { state: 'loading' }
  | { state: 'ready'; data: T }
  | { state: 'failed'; error: string };

/**
 * Loads a URL for the view that shows it. A new URL starts over; a new
 * `revision` reloads in the background, keeping what is on screen. Every view
 * reports a failed load the same way: in place of its content.
 */
export function useResource<T>(url: string | null, revision: string): Resource<T> {
  const [resource, setResource] = useState<Resource<T>>({ state: url ? 'loading' : 'idle' });
  const lastUrl = useRef(url);

  // biome-ignore lint/correctness/useExhaustiveDependencies: a new revision reloads the same URL
  useEffect(() => {
    if (!url) {
      setResource({ state: 'idle' });
      lastUrl.current = url;
      return undefined;
    }
    if (lastUrl.current !== url) {
      setResource({ state: 'loading' });
      lastUrl.current = url;
    }
    const controller = new AbortController();
    fetchJson<T>(url, { signal: controller.signal }).then(
      (data) => {
        if (!controller.signal.aborted) {
          setResource({ state: 'ready', data });
        }
      },
      (error: unknown) => {
        if (!controller.signal.aborted) {
          setResource({
            state: 'failed',
            error: error instanceof Error ? error.message : String(error),
          });
        }
      },
    );
    return () => controller.abort();
  }, [url, revision]);

  return resource;
}
