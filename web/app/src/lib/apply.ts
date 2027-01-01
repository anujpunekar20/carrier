// Every source's proper name, also of switched-off ones: old jobs can still come from them.
const COMPANY_PAGES = ['greenhouse', 'lever', 'ashby'];
const NAMES: Record<string, string> = {
	greenhouse: 'Greenhouse',
	lever: 'Lever',
	ashby: 'Ashby',
	hackernews: 'Hacker News',
	remotive: 'Remotive',
	jobicy: 'Jobicy',
	himalayas: 'Himalayas',
	arbeitnow: 'Arbeitnow',
	workingnomads: 'Working Nomads',
	weworkremotely: 'We Work Remotely'
};

export function sourceName(source: string): string {
	return Object.hasOwn(NAMES, source) ? NAMES[source] : source;
}

/** The text of the link to the job, in two parts: a narrow bar shows only the first. */
export function applyLabel(source: string): [string, string] {
	if (COMPANY_PAGES.includes(source)) return ['Apply', 'on company site'];
	return ['View', Object.hasOwn(NAMES, source) ? `on ${NAMES[source]}` : 'job posting'];
}
