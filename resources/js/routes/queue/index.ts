import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/queue', 'get');
export const restart = makeRoute('/queue/restart', 'post');
export const pause = makeRoute('/queue/pause', 'post');
export const resume = makeRoute('/queue/resume', 'post');
export const ping = makeRoute('/queue/ping', 'post');
export const recoverWorkflows = makeRoute('/queue/recover-workflows', 'post');
export const clear = makeRoute('/queue/clear', 'post');
export const retryAllFailed = makeRoute('/queue/failed/retry-all', 'post');
export const flushFailed = makeRoute('/queue/failed', 'delete');

export const retryFailed = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/failed/${extractId(id)}/retry`, 'post')(options);
retryFailed.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/failed/${extractId(id)}/retry`, 'post').url(options);

export const forgetFailed = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/failed/${extractId(id)}`, 'delete')(options);
forgetFailed.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/failed/${extractId(id)}`, 'delete').url(options);

export const retryWorkflow = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/workflows/${extractId(id)}/retry`, 'post')(options);
retryWorkflow.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/workflows/${extractId(id)}/retry`, 'post').url(options);

export const cancelWorkflow = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/workflows/${extractId(id)}/cancel`, 'post')(options);
cancelWorkflow.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/queue/workflows/${extractId(id)}/cancel`, 'post').url(options);
