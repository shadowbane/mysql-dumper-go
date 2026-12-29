import { makeRoute } from '../_helpers';

export const show = makeRoute('/system/update', 'get');
export const apply = makeRoute('/system/update', 'post');
