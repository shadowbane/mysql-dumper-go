import { extractId, makeRoute, type RouteQueryOptions } from '../_helpers';

export const index = makeRoute('/account-settings/passkeys', 'get');
export const options = makeRoute('/account-settings/passkeys/options', 'post');
export const store = makeRoute('/account-settings/passkeys', 'post');

export const update = (id: string | { id: string }, optionsArg?: RouteQueryOptions) =>
    makeRoute(`/account-settings/passkeys/${extractId(id)}`, 'patch')(optionsArg);
update.url = (id: string | { id: string }, optionsArg?: RouteQueryOptions) =>
    makeRoute(`/account-settings/passkeys/${extractId(id)}`, 'patch').url(optionsArg);

export const destroy = (id: string | { id: string }, optionsArg?: RouteQueryOptions) =>
    makeRoute(`/account-settings/passkeys/${extractId(id)}`, 'delete')(optionsArg);
destroy.url = (id: string | { id: string }, optionsArg?: RouteQueryOptions) =>
    makeRoute(`/account-settings/passkeys/${extractId(id)}`, 'delete').url(optionsArg);
