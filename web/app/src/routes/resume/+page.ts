import { error } from '@sveltejs/kit';
import { getResume } from '$lib/api';
import type { PageLoad } from './$types';

// Browser only: text entered before the page's JavaScript runs would skip the scrubber.
export const ssr = false;

export const load: PageLoad = async ({ url, fetch, parent }) => {
	const { user } = await parent();
	if (!user) return { resume: null };
	// error(): see routes/+page.ts
	return { resume: await getResume(fetch, url).catch((e) => error(e.status ?? 503, e.message)) };
};
