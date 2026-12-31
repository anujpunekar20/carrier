/** The PDF reader itself couldn't be loaded, so nothing is known about the file. */
export class ReaderError extends Error {}

async function loadReader() {
	// Loaded on demand because pdf.js is large. The legacy build also runs in
	// browsers without the newest JavaScript features.
	const [pdfjs, worker] = await Promise.all([
		import('pdfjs-dist/legacy/build/pdf.mjs'),
		import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url')
	]);
	pdfjs.GlobalWorkerOptions.workerSrc = worker.default;
	// Created here, not by getDocument, to tell a worker that didn't load from a bad PDF.
	const pdfWorker = new pdfjs.PDFWorker();
	await pdfWorker.promise;
	return { pdfjs, pdfWorker };
}

/** Reads a PDF's text in the browser; the file is never uploaded. */
export async function extractPdfText(file: File): Promise<string> {
	const data = await file.arrayBuffer();
	const { pdfjs, pdfWorker } = await loadReader().catch((cause) => {
		throw new ReaderError('PDF reader not loaded', { cause });
	});

	const task = pdfjs.getDocument({
		worker: pdfWorker,
		data,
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
		pdfWorker.destroy();
	}
}
