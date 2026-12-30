import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/destinations', 'get');
export const create = makeRoute('/destinations/create', 'get');
export const store = makeRoute('/destinations', 'post');
export const testConnectionData = makeRoute('/destinations/test', 'post');

export const edit = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/edit`, 'get')(options);
edit.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/edit`, 'get').url(options);

export const update = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}`, 'put')(options);
update.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}`, 'put').url(options);

export const destroy = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}`, 'delete')(options);
destroy.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}`, 'delete').url(options);

export const toggle = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/toggle`, 'post')(options);
toggle.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/toggle`, 'post').url(options);

export const testConnection = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/test`, 'post')(options);
testConnection.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/test`, 'post').url(options);

export const capacity = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/capacity`, 'get')(options);
capacity.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/destinations/${extractId(id)}/capacity`, 'get').url(options);
