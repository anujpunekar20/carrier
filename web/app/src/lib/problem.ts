import { error } from '@sveltejs/kit';
import { failure, isElsewhere, WRONG } from './api';

/** Why a page couldn't load. An object, so that the same message twice counts as new. */
export interface Problem {
	message: string;
}

/**
 * For loads, which return this as data. After error(), SvelteKit first asks the host for
 * version.json, without a time limit, so a silent host would leave the visitor with nothing.
 */
export function problem(e: unknown, url: URL, fallback = WRONG): Problem {
	// Nobody is looking: the link was only pressed so far, or the visitor has left. SvelteKit keeps
	// what a press loaded for the click, unless it is an error().
	if (isElsewhere(url)) error(503);
	return { message: failure(e, fallback) };
}
