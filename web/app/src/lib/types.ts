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
	status?: 'saved' | 'applied' | 'interview' | 'offer' | 'rejected';
	notes?: string;
}

export interface ListJobsResult {
	jobs: Job[];
	total: number;
	page: number;
	limit: number;
}

export interface ListJobsParams {
	q?: string;
	company?: string;
	location?: string;
	region?: 'india' | 'remote' | 'india_remote' | string;
	hide_senior?: boolean;
	employment_type?: string;
	source?: string;
	page?: number;
	limit?: number;
}
