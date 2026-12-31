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
		// interface PageState {}
		// interface Platform {}
	}
}

export {};
