import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/data-sources', 'get');
export const create = makeRoute('/data-sources/create', 'get');
export const store = makeRoute('/data-sources', 'post');
export const testConnectionData = makeRoute('/data-sources/test-connection', 'post');

export const edit = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}/edit`, 'get')(options);
edit.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}/edit`, 'get').url(options);

export const update = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}`, 'put')(options);
update.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}`, 'put').url(options);

export const destroy = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}`, 'delete')(options);
destroy.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}`, 'delete').url(options);

export const testConnection = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}/test-connection`, 'post')(options);

export const backup = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/data-sources/${extractId(id)}/backup`, 'post')(options);
