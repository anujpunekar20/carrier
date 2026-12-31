export let signInFailed = false;

/** Tidies the address before the router, or any page or link, reads it. */
export function init() {
	const url = new URL(location.href);
	signInFailed = url.searchParams.get('signin') === 'failed';
	if (signInFailed) url.searchParams.delete('signin');
	try {
		decodeURI(url.pathname);
	} catch {
		// the router would stop at a broken % and leave the page white
		url.pathname = url.pathname.replaceAll('%', '%25');
	}
	if (url.href !== location.href) history.replaceState(history.state, '', url);
}
