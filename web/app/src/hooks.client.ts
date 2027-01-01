import { BUSY, onWaking, WAKING } from '$lib/api';

export let signInProblem = '';

/** Until the layout draws, the page in app.html says what the app is waiting for. */
function reportWaiting() {
	const loading = document.getElementById('loading');
	const status = loading?.querySelector('[aria-live]');
	if (!loading || !status) return;
	// The app has started, so "Something went wrong" has to wait as long again.
	for (const text of loading.querySelectorAll('[aria-live], [role=alert]')) {
		for (const animation of text.getAnimations()) animation.currentTime = 0;
	}
	onWaking((on) => {
		loading.toggleAttribute('data-waking', on);
		status.textContent = on ? WAKING : 'Loading…';
	});
}

/** Applies the stylesheets that hooks.server.ts only preloads. If one fails, the app still starts. */
function applyStyles() {
	const preloads = [...document.querySelectorAll<HTMLLinkElement>('link[as=style]')];
	return Promise.all(
		preloads.map((preload) => {
			const styles = preload.cloneNode() as HTMLLinkElement;
			styles.rel = 'stylesheet';
			return new Promise((done) => {
				styles.onload = styles.onerror = done;
				preload.after(styles);
			});
		})
	);
}

/** Tidies the address before the router, or any page or link, reads it. */
function tidyAddress() {
	const url = new URL(location.href);
	const signin = url.searchParams.get('signin');
	if (signin === 'failed') signInProblem = "Sign-in didn't work. Please try again.";
	if (signin === 'busy') signInProblem = BUSY;
	if (signInProblem) url.searchParams.delete('signin');
	try {
		decodeURI(url.pathname);
	} catch {
		// the router would stop at a broken % and leave the page white
		url.pathname = url.pathname.replaceAll('%', '%25');
	}
	if (url.href !== location.href) history.replaceState(history.state, '', url);
}

/** SvelteKit waits for this before it starts. */
export async function init() {
	reportWaiting();
	tidyAddress();
	await applyStyles();
}
