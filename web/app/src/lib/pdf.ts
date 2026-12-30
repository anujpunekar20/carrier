/** Reads a PDF's text in the browser; the file is never uploaded. */
export async function extractPdfText(file: File): Promise<string> {
	// Loaded on demand because pdf.js is large. The legacy build also runs in
	// browsers without the newest JavaScript features.
	const [pdfjs, worker] = await Promise.all([
		import('pdfjs-dist/legacy/build/pdf.mjs'),
		import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url')
	]);
	pdfjs.GlobalWorkerOptions.workerSrc = worker.default;

	const task = pdfjs.getDocument({
		data: await file.arrayBuffer(),
		verbosity: pdfjs.VerbosityLevel.ERRORS
	});
	try {
		const doc = await task.promise;
		const pages: string[] = [];
		for (let n = 1; n <= doc.numPages; n++) {
			const { items } = await (await doc.getPage(n)).getTextContent();
			pages.push(items.map((i) => ('str' in i ? i.str + (i.hasEOL ? '\n' : '') : '')).join(''));
		}
		return pages.join('\n\n');
	} finally {
		await task.destroy();
	}
}
