import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/schedules', 'get');
export const create = makeRoute('/schedules/create', 'get');
export const store = makeRoute('/schedules', 'post');

export const show = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}`, 'get')(options);
show.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}`, 'get').url(options);

export const edit = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}/edit`, 'get')(options);
edit.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}/edit`, 'get').url(options);

export const update = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}`, 'put')(options);
update.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}`, 'put').url(options);

export const destroy = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}`, 'delete')(options);
destroy.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/schedules/${extractId(id)}`, 'delete').url(options);
