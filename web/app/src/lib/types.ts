export interface Job {
	id: number;
	title: string;
	company: string;
	url: string;
	source: string;
	scraped_at: string;
	location?: string;
	salary?: string;
	employment_type?: string;
	description?: string;
	/** Sanitized server-side (bluemonday) — safe for {@html}. */
	description_html?: string;
	posted_on?: string;
	edges?: { applications?: Application[] };
}

export interface User {
	id: number;
	email: string;
	name?: string;
}

export type AppStatus = 'saved' | 'applied' | 'interview' | 'offer' | 'rejected';

export interface Application {
	id: number;
	status: AppStatus;
	notes?: string;
	user_id: number;
	job_id: number;
}

/** What Undo brings back. */
export type Removed = Application & {
	problem?: string; // why it isn't sure that it was removed, or why undo failed
	gone?: boolean; // Carrier no longer has the job
};

export interface Resume {
	text: string;
	updated_at: string;
}

export const applicationOf = (j: Job) => j.edges?.applications?.[0];

export interface ListJobsResult {
	jobs: Job[];
	total: number;
	page: number;
	limit: number;
	sort: string; // 'fit' when applied
}

export interface ListJobsParams {
	q?: string;
	company?: string;
	location?: string;
	region?: 'india' | 'remote' | 'india_remote' | string;
	hide_senior?: boolean;
	employment_type?: string;
	source?: string;
	status?: '' | 'any' | AppStatus;
	sort?: '' | 'fit';
	page?: number;
	limit?: number;
}
