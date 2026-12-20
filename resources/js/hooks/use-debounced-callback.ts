import { useCallback, useEffect, useRef } from 'react';

/**
 * Returns a debounced wrapper around `callback` that fires only after `delay`
 * milliseconds have elapsed without another call. The most recent `callback` is
 * always the one invoked, so the returned function stays stable across renders.
 *
 * @param callback The function to debounce.
 * @param delay Debounce window in milliseconds.
 * @return A debounced function taking the same arguments as `callback`.
 */
export function useDebouncedCallback<TArgs extends unknown[]>(
    callback: (...args: TArgs) => void,
    delay: number,
): (...args: TArgs) => void {
    const timeoutRef = useRef<ReturnType<typeof setTimeout> | null>(null);
    const callbackRef = useRef(callback);

    useEffect(() => {
        callbackRef.current = callback;
    }, [callback]);

    useEffect(() => {
        return () => {
            if (timeoutRef.current) {
                clearTimeout(timeoutRef.current);
            }
        };
    }, []);

    return useCallback(
        (...args: TArgs) => {
            if (timeoutRef.current) {
                clearTimeout(timeoutRef.current);
            }
            timeoutRef.current = setTimeout(() => {
                callbackRef.current(...args);
            }, delay);
        },
        [delay],
    );
}
