import { getJob, WRONG, type RequestError } from '$lib/api';
import { problem } from '$lib/problem';
import type { PageLoad } from './$types';

const GONE = 'This job is no longer listed.';

export const load: PageLoad = async ({ params, url, fetch }) => {
	if (!/^\d+$/.test(params.id)) return { problem: { message: GONE } };
	try {
		return { job: await getJob(Number(params.id), fetch, url) };
	} catch (e) {
		// 400: the number is too large
		const gone = [400, 404].includes((e as RequestError).status ?? 0);
		return { problem: problem(e, url, gone ? GONE : WRONG) };
	}
};
