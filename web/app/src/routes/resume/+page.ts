import { getResume } from '$lib/api';
import { problem } from '$lib/problem';
import type { PageLoad } from './$types';

// Browser only: text entered before the page's JavaScript runs would skip the scrubber.
export const ssr = false;

export const load: PageLoad = async ({ url, fetch, parent }) => {
	const { user, userError } = await parent();
	if (userError) return { problem: problem(userError, url) };
	if (!user) return { resume: null };
	try {
		return { resume: await getResume(fetch, url) };
	} catch (e) {
		return { problem: problem(e, url) };
	}
};
