import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/settings', 'get');

export const edit = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/settings/${extractId(id)}/edit`, 'get')(options);
edit.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/settings/${extractId(id)}/edit`, 'get').url(options);

export const update = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/settings/${extractId(id)}`, 'put')(options);
update.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/settings/${extractId(id)}`, 'put').url(options);
