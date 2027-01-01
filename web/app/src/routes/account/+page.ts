import { problem } from '$lib/problem';
import type { PageLoad } from './$types';

/** The layout loads the account. This only says so if that didn't work. */
export const load: PageLoad = async ({ url, parent }) => {
	const { userError } = await parent();
	return userError ? { problem: problem(userError, url) } : {};
};
