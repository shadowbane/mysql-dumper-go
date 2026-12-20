import { type Ref, useEffect, useImperativeHandle, useRef, useState } from 'react';

interface TurnstileRenderOptions {
    sitekey: string;
    action?: string;
    size?: 'normal' | 'flexible' | 'compact';
    callback: (token: string) => void;
    'expired-callback': () => void;
    'error-callback': () => void;
    'timeout-callback': () => void;
}

interface TurnstileApi {
    render(container: HTMLElement, options: TurnstileRenderOptions): string | undefined;
    reset(widgetId?: string): void;
    remove(widgetId?: string): void;
}

declare global {
    interface Window {
        turnstile?: TurnstileApi;
    }
}

const SCRIPT_URL = 'https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit';

let scriptPromise: Promise<void> | null = null;

function loadTurnstile(): Promise<void> {
    if (window.turnstile) {
        return Promise.resolve();
    }

    if (!scriptPromise) {
        scriptPromise = new Promise<void>((resolve, reject) => {
            const script = document.createElement('script');
            script.src = SCRIPT_URL;
            script.async = true;
            script.onload = () => resolve();
            script.onerror = () => {
                scriptPromise = null;
                script.remove();
                reject(new Error('Turnstile failed to load'));
            };
            document.head.appendChild(script);
        });
    }

    return scriptPromise;
}

export interface TurnstileHandle {
    reset(): void;
}

interface TurnstileWidgetProps {
    siteKey: string | null | undefined;
    onToken: (token: string) => void;
    action?: string;
    className?: string;
    ref?: Ref<TurnstileHandle>;
}

export default function TurnstileWidget({ siteKey, onToken, action, className, ref }: TurnstileWidgetProps) {
    const containerRef = useRef<HTMLDivElement>(null);
    const widgetIdRef = useRef<string | null>(null);
    const onTokenRef = useRef(onToken);
    const [loadFailed, setLoadFailed] = useState(false);

    useEffect(() => {
        onTokenRef.current = onToken;
    }, [onToken]);

    useImperativeHandle(
        ref,
        () => ({
            reset() {
                onTokenRef.current('');
                if (widgetIdRef.current && window.turnstile) {
                    window.turnstile.reset(widgetIdRef.current);
                }
            },
        }),
        [],
    );

    useEffect(() => {
        if (!siteKey) {
            return;
        }

        let cancelled = false;
        const clearToken = () => onTokenRef.current('');

        loadTurnstile()
            .then(() => {
                if (cancelled || !containerRef.current || !window.turnstile) {
                    return;
                }

                setLoadFailed(false);
                widgetIdRef.current =
                    window.turnstile.render(containerRef.current, {
                        sitekey: siteKey,
                        action,
                        size: 'flexible',
                        callback: (token) => onTokenRef.current(token),
                        'expired-callback': clearToken,
                        'error-callback': clearToken,
                        'timeout-callback': clearToken,
                    }) ?? null;
            })
            .catch(() => {
                if (!cancelled) {
                    setLoadFailed(true);
                }
            });

        return () => {
            cancelled = true;
            if (widgetIdRef.current && window.turnstile) {
                window.turnstile.remove(widgetIdRef.current);
            }
            widgetIdRef.current = null;
        };
    }, [siteKey, action]);

    if (!siteKey) {
        return null;
    }

    return (
        <div className={className}>
            <div ref={containerRef} />
            {loadFailed && (
                <p className="mt-1 text-sm text-destructive">
                    The security check could not load. Check your connection or ad blocker, then refresh the page.
                </p>
            )}
        </div>
    );
}
