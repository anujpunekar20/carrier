import { getResume } from '$lib/api';
import type { PageLoad } from './$types';

// Browser only: text entered before the page's JavaScript runs would skip the scrubber.
export const ssr = false;

export const load: PageLoad = async ({ fetch, parent }) => {
	const { user } = await parent();
	return { resume: user ? await getResume(fetch) : null };
};
