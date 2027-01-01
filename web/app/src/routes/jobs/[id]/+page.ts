import { error } from '@sveltejs/kit';
import { getJob } from '$lib/api';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, url, fetch }) => {
	// error(): see routes/+page.ts
	const job = await getJob(Number(params.id), fetch, url).catch((e) =>
		error(e.status ?? 503, e.message)
	);
	return { job };
};
