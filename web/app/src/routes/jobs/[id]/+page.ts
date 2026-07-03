import { getJob } from '$lib/api';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, fetch }) => {
	const job = await getJob(Number(params.id), fetch);
	return { job };
};
