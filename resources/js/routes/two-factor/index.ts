import { makeRoute } from '../_helpers';

export const show = makeRoute('/account-settings/two-factor', 'get');
export const enable = makeRoute('/user/two-factor-authentication', 'post');
export const disable = makeRoute('/user/two-factor-authentication', 'delete');
export const confirm = makeRoute('/user/confirmed-two-factor-authentication', 'post');
export const qrCode = makeRoute('/user/two-factor-qr-code', 'get');
export const secretKey = makeRoute('/user/two-factor-secret-key', 'get');
export const recoveryCodes = makeRoute('/user/two-factor-recovery-codes', 'get');
export const regenerateRecoveryCodes = makeRoute('/user/two-factor-recovery-codes', 'post');
