import type { AppStatus, Application, Job, ListJobsParams, ListJobsResult, User } from './types';

const BASE = '/api/v1';

type Fetch = typeof fetch;

async function request<T>(fetchFn: Fetch, path: string, init?: RequestInit): Promise<T> {
	let res: Response;
	try {
		res = await fetchFn(`${BASE}${path}`, init);
	} catch (e) {
		throw new Error(`Network error: ${e instanceof Error ? e.message : String(e)}`, { cause: e });
	}
	if (!res.ok) {
		const body = await res.json().catch(() => ({ error: res.statusText }));
		throw new Error(body.error ?? res.statusText);
	}
	if (res.status === 204) return undefined as T;
	return res.json();
}

export function listJobs(
	params: ListJobsParams = {},
	fetchFn: Fetch = fetch
): Promise<ListJobsResult> {
	const q = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) {
		if (v !== undefined && v !== '') q.set(k, String(v));
	}
	const qs = q.toString();
	return request<ListJobsResult>(fetchFn, `/jobs/list${qs ? `?${qs}` : ''}`);
}

export function getJob(id: number, fetchFn: Fetch = fetch): Promise<Job> {
	return request<Job>(fetchFn, `/jobs/${id}`);
}

export function saveApplication(
	id: number,
	body: { status?: AppStatus; notes?: string }
): Promise<Application> {
	return request<Application>(fetch, `/jobs/${id}/application`, {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});
}

export function deleteApplication(id: number): Promise<void> {
	return request<void>(fetch, `/jobs/${id}/application`, { method: 'DELETE' });
}

export async function me(fetchFn: Fetch = fetch): Promise<User | null> {
	const res = await fetchFn(`${BASE}/auth/me`);
	if (res.status === 401) return null;
	if (!res.ok) throw new Error(res.statusText);
	return res.json();
}

export function logout(): Promise<void> {
	return request<void>(fetch, '/auth/logout', { method: 'POST' });
}

export function signInHref(url: URL): string {
	return `${BASE}/auth/google?return_to=${encodeURIComponent(url.pathname + url.search)}`;
}
