import type { Handle } from '@sveltejs/kit';

/**
 * Runs only during the build. A browser draws nothing until every stylesheet in the head has
 * arrived, so the loading page in app.html would wait for the app's own. Links to them below that
 * page aren't enough: Safari and Firefox still draw nothing. So they are only preloaded, and
 * hooks.client.ts applies them.
 */
export const handle: Handle = ({ event, resolve }) =>
	resolve(event, {
		transformPageChunk: ({ html }) =>
			html.replace(/(<link href="[^"]+") rel="stylesheet">/g, '$1 rel="preload" as="style">')
	});
