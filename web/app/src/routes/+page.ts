import { listJobs } from '$lib/api';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url }) => {
	const params = {
		q: url.searchParams.get('q') ?? undefined,
		company: url.searchParams.get('company') ?? undefined,
		location: url.searchParams.get('location') ?? undefined,
		source: url.searchParams.get('source') ?? undefined,
		page: Number(url.searchParams.get('page') ?? 1),
		limit: 20
	};
	const result = await listJobs(params);
	return { result, params };
};
