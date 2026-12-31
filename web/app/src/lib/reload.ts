import { stopWaiting } from '$lib/api';
import { goto, invalidateAll } from '$app/navigation';
import { navigating, page } from '$app/state';

let link: string | undefined; // the last clicked link that was loaded again: that makes it a goto

/**
 * Loads the page again. If the visitor is on the way to another address, that one is loaded:
 * an invalidation would cancel the way there, and SvelteKit would report it as pending forever.
 */
export async function reload(invalidate = invalidateAll) {
	const { to, type } = navigating;
	if (!to) return invalidate();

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
