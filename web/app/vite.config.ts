import adapter from '@sveltejs/adapter-static';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { defineConfig } from 'vite';

export default defineConfig({
	plugins: [
		tailwindcss(),
		sveltekit({
			compilerOptions: {
				runes: ({ filename }) =>
					filename.split(/[/\\]/).includes('node_modules') ? undefined : true
			},
			adapter: adapter({ fallback: '200.html' }),
			// Written into 200.html, with the hash of SvelteKit's start script. The server adds
			// frame-ancestors (internal/middleware), which browsers ignore inside a page.
			csp: {
				mode: 'hash',
				directives: {
					'default-src': ['self'],
					'script-src': ['self'],
					'style-src': ['self'],
					// SvelteKit hides its page announcer for screen readers with a style attribute
					'style-src-attr': ['unsafe-inline'],
					'img-src': ['self', 'data:'], // data: for the image in app.html
					'connect-src': ['self'],
					'worker-src': ['self'],
					'font-src': ['self'],
					'object-src': ['none'],
					'form-action': ['self'],
					'base-uri': ['self']
				}
			}
		})
	],
	server: {
		proxy: {
			'/api': 'http://localhost:3000'
		}
	}
});
