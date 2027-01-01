// See https://svelte.dev/docs/kit/types#app.d.ts
// for information about these interfaces
declare global {
	namespace App {
		// interface Error {}
		// interface Locals {}
		interface PageData {
			/** The layout shows it instead of the page. */
			problem?: import('$lib/problem').Problem;
		}
		interface PageState {
			/** The id of the account just deleted. The layout says so until the visitor goes elsewhere. */
			deletedUser?: number;
		}
		// interface Platform {}
	}
}

export {};
