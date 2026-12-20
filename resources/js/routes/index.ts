import { makeRoute } from './_helpers';

export const home = makeRoute('/', 'get');
export const dashboard = makeRoute('/dashboard', 'get');
export const login = makeRoute('/login', 'get');
export const logout = makeRoute('/logout', 'post');
export const register = makeRoute('/login', 'get');
