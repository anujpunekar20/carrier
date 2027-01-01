import { me, type RequestError } from '$lib/api';
import type { User } from '$lib/types';
import type { LayoutLoad } from './$types';

// The site is static files served by the API; every page renders in the browser.
export const ssr = false;

/**
 * With userError, nobody knows whether the visitor is signed in. It is data because an error here
 * makes SvelteKit open the address again, which may show the host's error page.
 */
export const load: LayoutLoad = async ({
	fetch,
	url,
	untrack
}): Promise<{ user: User | null; userError?: RequestError }> => {
	// untrack: a check that worked is kept when the address changes
	const page = untrack(() => new URL(url));
	try {
		return { user: await me(fetch, page) };
	} catch (e) {
		void url.href; // a check that failed runs again when the address changes
		return { user: null, userError: e as RequestError };
	}
};
