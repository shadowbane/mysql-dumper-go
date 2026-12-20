import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/menu-item', 'get');
export const create = makeRoute('/menu-item/create', 'get');
export const store = makeRoute('/menu-item', 'post');
export const reorder = makeRoute('/menu-item/reorder', 'get');
export const saveReorder = makeRoute('/menu-item/reorder', 'post');

export const edit = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/menu-item/${extractId(id)}/edit`, 'get')(options);
edit.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/menu-item/${extractId(id)}/edit`, 'get').url(options);

export const update = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/menu-item/${extractId(id)}`, 'put')(options);
update.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/menu-item/${extractId(id)}`, 'put').url(options);

export const destroy = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/menu-item/${extractId(id)}`, 'delete')(options);
destroy.url = (id: number | string | { id: number | string }, options?: RouteQueryOptions) =>
    makeRoute(`/menu-item/${extractId(id)}`, 'delete').url(options);
