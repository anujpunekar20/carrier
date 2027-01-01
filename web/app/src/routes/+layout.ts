import { me } from '$lib/api';
import type { LayoutLoad } from './$types';

// The site is static files served by the API; every page renders in the browser.
export const ssr = false;

export const load: LayoutLoad = async ({ fetch }) => ({ user: await me(fetch) });
