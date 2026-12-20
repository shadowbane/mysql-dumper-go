import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/role', 'get');
export const create = makeRoute('/role/create', 'get');
export const store = makeRoute('/role', 'post');

export const edit = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/role/${extractId(id)}/edit`, 'get')(options);
edit.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/role/${extractId(id)}/edit`, 'get').url(options);

export const update = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/role/${extractId(id)}`, 'put')(options);
update.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/role/${extractId(id)}`, 'put').url(options);

export const destroy = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/role/${extractId(id)}`, 'delete')(options);
destroy.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/role/${extractId(id)}`, 'delete').url(options);
