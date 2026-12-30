import type {
	AppStatus,
	Application,
	Job,
	ListJobsParams,
	ListJobsResult,
	Resume,
	User
} from './types';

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
		// statusText is empty over HTTP/2
		const message = body.error || res.statusText || `Request failed (${res.status})`;
		throw Object.assign(new Error(message), { status: res.status });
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

function nullIf404(e: Error & { status?: number }): null {
	if (e.status === 404) return null;
	throw e;
}

export function getResume(fetchFn: Fetch = fetch): Promise<Resume | null> {
	return request<Resume>(fetchFn, '/resume').catch(nullIf404);
}

export function saveResume(text: string): Promise<Resume> {
	return request<Resume>(fetch, '/resume', {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ text })
	});
}

/** Succeeds if the resume is already gone. */
export async function deleteResume(): Promise<void> {
	await request<void>(fetch, '/resume', { method: 'DELETE' }).catch(nullIf404);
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
