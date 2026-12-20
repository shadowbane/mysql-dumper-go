export interface RouteDefinition<M extends string = 'get'> {
    url: string;
    method: M;
}

export interface RouteFormDefinition<M extends string = 'get'> {
    action: string;
    method: M;
}

export type RouteQueryOptions = {
    query?: Record<string, string | number | boolean | null | undefined>;
    mergeQuery?: Record<string, string | number | boolean | null | undefined>;
};

export function applyQuery(path: string, options?: RouteQueryOptions): string {
    const query = options?.query ?? options?.mergeQuery;
    if (!query) return path;
    const params = new URLSearchParams();
    for (const [k, v] of Object.entries(query)) {
        if (v !== undefined && v !== null && v !== '') {
            params.set(k, String(v));
        }
    }
    const qs = params.toString();
    return qs ? `${path}?${qs}` : path;
}

export function makeRoute<M extends 'get' | 'post' | 'put' | 'patch' | 'delete'>(
    path: string,
    method: M,
) {
    const fn = (options?: RouteQueryOptions): RouteDefinition<M> => ({
        url: applyQuery(path, options),
        method,
    });
    fn.url = (options?: RouteQueryOptions) => applyQuery(path, options);
    fn.form = (options?: RouteQueryOptions): RouteFormDefinition<M extends 'put' | 'patch' | 'delete' ? 'post' : M> => {
        const isSpoofed = method === 'put' || method === 'patch' || method === 'delete';
        const base = applyQuery(path, options);
        return {
            action: isSpoofed ? `${base}${base.includes('?') ? '&' : '?'}_method=${method.toUpperCase()}` : base,
            method: (isSpoofed ? 'post' : method) as M extends 'put' | 'patch' | 'delete' ? 'post' : M,
        };
    };
    return fn;
}

export function extractId(arg: number | string | { id: number | string } | { user: number | string }): string {
    if (typeof arg === 'object' && arg !== null) {
        if ('id' in arg) return String(arg.id);
        if ('user' in arg) return String(arg.user);
    }
    return String(arg);
}
