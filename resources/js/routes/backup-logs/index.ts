import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/backup-logs', 'get');

export const show = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/backup-logs/${extractId(id)}`, 'get')(options);
show.url = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/backup-logs/${extractId(id)}`, 'get').url(options);

export const lock = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/backup-logs/${extractId(id)}/lock`, 'post')(options);

export const retry = (id: string | { id: string }, options?: RouteQueryOptions) =>
    makeRoute(`/backup-logs/${extractId(id)}/retry`, 'post')(options);

export const downloadFile = (logId: string, fileId: string) =>
    `/backup-logs/${logId}/files/${fileId}/download`;

export const deleteFile = (logId: string, fileId: string, options?: RouteQueryOptions) =>
    makeRoute(`/backup-logs/${logId}/files/${fileId}`, 'delete')(options);
