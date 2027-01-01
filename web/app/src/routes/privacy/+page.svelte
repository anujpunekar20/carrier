<script lang="ts">
	import { LAST_UPDATED } from '$lib/legal';
</script>

<article class="legal">
	<h1>Privacy</h1>
	<p class="text-sm text-gray-500">Last updated: {LAST_UPDATED}</p>
	<p>
		Carrier is a free job search site, run by Anuj Punekar. You can search and read jobs without an
		account. This page says what we store when you sign in, who else handles it, and how to delete
		it.
	</p>
	<h2>What we store</h2>
	<ul>
		<li>
			<strong>Your account:</strong> your email address, name and Google account ID. They come from Google
			when you sign in. We never see your Google password.
		</li>
		<li><strong>Jobs you track:</strong> the jobs you save, with their status and your notes.</li>
		<li>
			<strong>Your resume, if you add one:</strong> its text, and a list of numbers made from the text
			that is used to compare it with jobs. If you choose a PDF, your browser reads it. The file itself
			is never uploaded. Your browser also removes contact details such as email addresses and phone numbers
			that it recognizes. It can miss some, so check the text before you save.
		</li>
		<li>
			<strong>A daily count of resume saves,</strong> under a scrambled form of your Google account ID.
			It stops one person from using up the daily limit. It's deleted when someone saves a resume on a
			later day.
		</li>
	</ul>
	<h2>What we use it for</h2>
	<p>
		To sign you in, show your saved jobs, and sort jobs by how well they match your resume. We don't
		sell your data, show ads, or use analytics or tracking.
	</p>
	<h2>Who else handles it</h2>
	<table>
		<thead>
			<tr>
				<th scope="col">Who</th>
				<th scope="col">What for</th>
			</tr>
		</thead>
		<tbody>
			<tr>
				<td>Google</td>
				<td>Signing you in</td>
			</tr>
			<tr>
				<td>Render (server in Singapore)</td>
				<td>Runs the site. Every request passes through it</td>
			</tr>
			<tr>
				<td>Neon (database in Singapore)</td>
				<td>Stores everything listed above</td>
			</tr>
			<tr>
				<td>Voyage AI</td>
				<td
					>Receives your resume text when you save it, and returns the numbers used for matching. It
					doesn't keep the text or train on it</td
				>
			</tr>
		</tbody>
	</table>
	<p>Links to jobs take you to other sites, which have their own privacy policies.</p>
	<h2>Cookies</h2>
	<p>
		We use two cookies, both needed for signing in. One keeps you signed in for up to 30 days. The
		other exists only while you sign in, for at most 10 minutes.
	</p>
	<h2>Logs</h2>
	<p>
		Our server logs record the address of the page or data requested, the time, and your IP address.
		We use them to fix problems and stop abuse. They never contain your resume or notes.
	</p>
	<h2>Deleting your data</h2>
	<ul>
		<li><strong>Your resume:</strong> open Resume and choose Delete resume.</li>
		<li><strong>A tracked job:</strong> remove it from the job's page.</li>
		<li>
			<strong>Everything:</strong> click your name, then Delete my account. This deletes your account,
			resume, saved jobs and notes right away.
		</li>
	</ul>
	<p>
		Copies in our backups are deleted within 30 days. The daily count described above stays until
		someone saves a resume on a later day.
	</p>
	<h2>Questions</h2>
	<p>
		Write to <a href="mailto:itscarriersupport@gmail.com">itscarriersupport@gmail.com</a>, also if
		you want a copy of your data or want something corrected.
	</p>
	<p>If this page changes in a way that matters, we'll update the date at the top.</p>
</article>
