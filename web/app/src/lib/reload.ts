import { stopWaiting } from '$lib/api';
import { goto, invalidateAll } from '$app/navigation';
import { navigating, page } from '$app/state';
import { writable } from 'svelte/store';

/**
 * How much is under way that SvelteKit doesn't report as a navigation. Count only what is sure to
 * end: a goto or an invalidation doesn't while the code of its page is missing.
 */
export const working = writable(0);

export async function track(work: Promise<void>) {
	working.update((n) => n + 1);
	try {
		await work;
	} finally {
		// Later, so that the bar stays if more work follows at once.
		setTimeout(() => working.update((n) => n - 1));
	}
}

let arrive = () => {};
let arrived: Promise<void>;
/** Ends the wait for reloads of the page before. The layout calls it after every navigation. */
export function onArrival() {
	arrive();
	arrived = new Promise((resolve) => (arrive = resolve));
}

let link: string | undefined; // the last clicked link that was loaded again: that makes it a goto

/**
 * Loads the page again. If the visitor is on the way to another address, that one is loaded:
 * an invalidation would cancel the way there, and SvelteKit would report it as pending forever.
 */
export async function reload(invalidate = invalidateAll) {
	const { to, type } = navigating;
	if (!to) return track(Promise.race([invalidate(), arrived]));

	const { href } = to.url;
	link = type === 'link' || href === link ? href : undefined;
	const samePath = to.url.pathname === page.url.pathname;
	const loaded = goto(to.url, {
		invalidateAll: true,
		keepFocus: samePath,
		// As the first attempt did: filters replace the history entry, links add one, and after Back
		// the browser is at the address already.
		replaceState: href === location.href || (samePath && !link)
	});
	// Only now does nobody use the first attempt's answers. Browsers hold back a request while the
	// same one is still open.
	stopWaiting();
	await loaded;
}
