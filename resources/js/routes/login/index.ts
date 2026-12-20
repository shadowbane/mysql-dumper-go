import { makeRoute } from '../_helpers';

export const create = makeRoute('/login', 'get');
export const store = makeRoute('/login', 'post');
export const requestToken = makeRoute('/login/request-token', 'post');
export const resendToken = makeRoute('/login/resend-token', 'post');
export const resetEmail = makeRoute('/login/reset-email', 'post');
export const verifyToken = makeRoute('/login/verify-token', 'post');
export const passkeyOptions = makeRoute('/login/passkey/options', 'post');
export const passkeyVerify = makeRoute('/login/passkey/verify', 'post');
