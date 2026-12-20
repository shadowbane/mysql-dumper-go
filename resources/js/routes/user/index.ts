import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/user', 'get');
export const create = makeRoute('/user/create', 'get');
export const store = makeRoute('/user', 'post');
export const stopImpersonate = makeRoute('/stop-impersonating', 'post');

export const edit = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/user/${extractId(id)}/edit`, 'get')(options);
edit.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/user/${extractId(id)}/edit`, 'get').url(options);

export const update = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/user/${extractId(id)}`, 'put')(options);
update.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/user/${extractId(id)}`, 'put').url(options);

export const destroy = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/user/${extractId(id)}`, 'delete')(options);
destroy.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/user/${extractId(id)}`, 'delete').url(options);

export const impersonate = (
    id: number | string | { id: number | string } | { user: number | string },
    options?: RouteQueryOptions,
) => makeRoute(`/user/${extractId(id)}/impersonate`, 'post')(options);
impersonate.url = (
    id: number | string | { id: number | string } | { user: number | string },
    options?: RouteQueryOptions,
) => makeRoute(`/user/${extractId(id)}/impersonate`, 'post').url(options);
