import { makeRoute } from '../_helpers';

export const edit = makeRoute('/account-settings/profile', 'get');
export const update = makeRoute('/account-settings/profile', 'patch');
export const destroy = makeRoute('/account-settings/profile', 'delete');
