import { error } from '@sveltejs/kit';
import { listJobs } from '$lib/api';
import type { ListJobsParams } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, fetch, parent }) => {
	const { user } = await parent();
	const params = {
		q: url.searchParams.get('q') ?? undefined,
		company: url.searchParams.get('company') ?? undefined,
		region: url.searchParams.get('region') ?? undefined,
		senior: url.searchParams.get('senior') ?? undefined, // 'show' to include senior roles
		source: url.searchParams.get('source') ?? undefined,
		// anonymous requests with status get a 401
		status: (user
			? (url.searchParams.get('status') ?? undefined)
			: undefined) as ListJobsParams['status'],
		// so do anonymous requests with sort=fit
		sort: (user && url.searchParams.get('sort') === 'fit'
			? 'fit'
			: undefined) as ListJobsParams['sort'],
		employment_type: url.searchParams.get('employment_type') ?? undefined,
		page: Number(url.searchParams.get('page') ?? 1),
		limit: 20
	};
	const { senior, ...rest } = params;
	// SvelteKit answers any other kind of error by looking for a new deployment, and may then open
	// this page even if the visitor has gone elsewhere.
	const result = await listJobs({ ...rest, hide_senior: senior !== 'show' }, fetch, url).catch(
		(e) => error(e.status ?? 503, e.message)
	);
	return { result, params };
};
