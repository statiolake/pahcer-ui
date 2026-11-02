import { useCallback, useEffect, useRef, useState } from 'react';

/**
 * Which tree nodes are expanded, and their children (null while first loading).
 * Any number can be open. All of them reload when `refreshKey` changes, keeping
 * the old children on screen until the new ones arrive.
 */
export function useExpandedChildren<K, V>(
  load: (key: K, signal: AbortSignal) => Promise<V>,
  onError: (error: unknown) => void,
  refreshKey: string,
) {
  const [expanded, setExpanded] = useState<ReadonlyMap<K, V | null>>(new Map());
  const controllers = useRef(new Map<K, AbortController>());
  const loadRef = useRef(load);
  loadRef.current = load;

  const fetchChildren = useCallback(
    (key: K) => {
      controllers.current.get(key)?.abort();
      const controller = new AbortController();
      controllers.current.set(key, controller);
      loadRef.current(key, controller.signal).then(
        (children) => {
          if (!controller.signal.aborted) {
            setExpanded((current) =>
              current.has(key) ? new Map(current).set(key, children) : current,
            );
          }
        },
        (error) => {
          if (!controller.signal.aborted) {
            onError(error);
          }
        },
      );
    },
    [onError],
  );

  const open = useCallback(
    (key: K) => {
      setExpanded((current) => (current.has(key) ? current : new Map(current).set(key, null)));
      fetchChildren(key);
    },
    [fetchChildren],
  );

  const expandedRef = useRef(expanded);
  expandedRef.current = expanded;

  const toggle = useCallback(
    (key: K) => {
      if (!expandedRef.current.has(key)) {
        open(key);
        return;
      }
      controllers.current.get(key)?.abort();
      controllers.current.delete(key);
      setExpanded((current) => {
        const next = new Map(current);
        next.delete(key);
        return next;
      });
    },
    [open],
  );

  // biome-ignore lint/correctness/useExhaustiveDependencies: refreshKey is the trigger
  useEffect(() => {
    for (const key of expandedRef.current.keys()) {
      fetchChildren(key);
    }
  }, [refreshKey, fetchChildren]);

  useEffect(() => {
    const active = controllers.current;
    return () => {
      for (const controller of active.values()) {
        controller.abort();
      }
    };
  }, []);

  return { expanded, open, toggle };
}
