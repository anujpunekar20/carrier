import { listJobs } from '$lib/api';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, fetch }) => {
	const params = {
		q: url.searchParams.get('q') ?? undefined,
		company: url.searchParams.get('company') ?? undefined,
		region: url.searchParams.get('region') ?? undefined,
		senior: url.searchParams.get('senior') ?? undefined, // 'show' to include senior roles
		source: url.searchParams.get('source') ?? undefined,
		employment_type: url.searchParams.get('employment_type') ?? undefined,
		page: Number(url.searchParams.get('page') ?? 1),
		limit: 20
	};
	const { senior, ...rest } = params;
	const result = await listJobs({ ...rest, hide_senior: senior !== 'show' }, fetch);
	return { result, params };
};
