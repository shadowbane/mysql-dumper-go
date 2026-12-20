import { makeRoute } from '../../_helpers';

export const show = makeRoute('/two-factor-challenge', 'get');
export const store = makeRoute('/two-factor-challenge', 'post');
