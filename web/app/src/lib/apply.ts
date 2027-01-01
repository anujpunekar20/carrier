// Keep in sync with the scrapers registered in cmd/scraper/main.go.
const COMPANY_PAGES = ['greenhouse', 'lever', 'ashby'];
const BOARDS: Record<string, string> = {
	hackernews: 'Hacker News',
	remotive: 'Remotive',
	jobicy: 'Jobicy',
	himalayas: 'Himalayas',
	arbeitnow: 'Arbeitnow',
	workingnomads: 'Working Nomads',
	weworkremotely: 'We Work Remotely'
};

/** The text of the link to the job, in two parts: a narrow bar shows only the first. */
export function applyLabel(source: string): [string, string] {
	if (COMPANY_PAGES.includes(source)) return ['Apply', 'on company site'];
	return ['View', Object.hasOwn(BOARDS, source) ? `on ${BOARDS[source]}` : 'job posting'];
}
