import { listJobs } from '$lib/api';
import { problem } from '$lib/problem';
import type { ListJobsParams } from '$lib/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ url, fetch, parent }) => {
	const status = (url.searchParams.get('status') ?? undefined) as ListJobsParams['status'];
	const sort: ListJobsParams['sort'] = url.searchParams.get('sort') === 'fit' ? 'fit' : undefined;
	// Anonymous requests with these get a 401. All others needn't wait for the sign-in check.
	const { user, userError } = status || sort ? await parent() : { user: null };
	const personal = !!(user || userError);
	const params = {
		q: url.searchParams.get('q') ?? undefined,
		company: url.searchParams.get('company') ?? undefined,
		region: url.searchParams.get('region') ?? undefined,
		senior: url.searchParams.get('senior') ?? undefined, // 'show' to include senior roles
		source: url.searchParams.get('source') ?? undefined,
		status: personal ? status : undefined,
		sort: personal ? sort : undefined,
		employment_type: url.searchParams.get('employment_type') ?? undefined,
		page: Number(url.searchParams.get('page') ?? 1),
		limit: 20
	};
	const { senior, ...rest } = params;
	// A tracked job must not seem lost because it is senior.
	const hide_senior = params.status ? undefined : senior !== 'show';
	const asked = performance.now(); // what the visitor changed later isn't in the result
	try {
		// Carrier never answered the check: don't make the visitor wait as long again.
		if (userError && !userError.status) throw userError;
		const result = await listJobs({ ...rest, hide_senior }, fetch, url);
		return { params, asked, result };
	} catch (e) {
		return { params, asked, failed: problem(e, url) };
	}
};
