import type { Job, ListJobsParams, ListJobsResult } from './types';

const BASE = '/api/v1';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
	const res = await fetch(`${BASE}${path}`, init);
	if (!res.ok) {
		const body = await res.json().catch(() => ({ error: res.statusText }));
		throw new Error(body.error ?? res.statusText);
	}
	if (res.status === 204) return undefined as T;
	return res.json();
}

export function listJobs(params: ListJobsParams = {}, fetchFn = fetch): Promise<ListJobsResult> {
	const q = new URLSearchParams();
	for (const [k, v] of Object.entries(params)) {
		if (v !== undefined && v !== '') q.set(k, String(v));
	}
	const qs = q.toString();
	return request<ListJobsResult>(`/jobs/list${qs ? `?${qs}` : ''}`, { signal: undefined });
}

export function getJob(id: number): Promise<Job> {
	return request<Job>(`/jobs/${id}`);
}

export function updateJob(id: number, patch: { status?: Job['status']; notes?: string }): Promise<Job> {
	return request<Job>(`/jobs/${id}`, {
		method: 'PATCH',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(patch)
	});
}

export function deleteJob(id: number): Promise<void> {
	return request<void>(`/jobs/${id}`, { method: 'DELETE' });
}
