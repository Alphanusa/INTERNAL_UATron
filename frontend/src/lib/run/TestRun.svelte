<script lang="ts">
	import type { Test, TestReport, Verdict } from '$lib/bindings/github.com/alphanusa/uatron';

	// One test row inside a chain. Keeps its own expand/collapse state.
	// Verdict + note editing bubble up via callbacks so the parent stays
	// the single source of truth.
	let {
		test,
		testIndex,
		report,
		verdict,
		running,
		collapseNonce = 0,
		expandNonce = 0,
		onRun,
		onRunFrom,
		onVerdict,
	}: {
		test: Test;
		testIndex: number;
		report: TestReport | null;
		verdict: Verdict | null;
		running: boolean;
		// Bumped by the RunPanel's Collapse All / Expand All buttons.
		collapseNonce?: number;
		expandNonce?: number;
		onRun: () => void;
		onRunFrom: () => void;
		onVerdict: (value: string, note: string) => void;
	} = $props();

	// Whole-card collapse — hides description, expected, hasil aktual,
	// verdict textarea. Header (id/name/mode/status/verdict chip/run
	// buttons) stays visible so the tester can still act on the row.
	let collapsed = $state<boolean>(false);
	$effect(() => {
		if (collapseNonce > 0) collapsed = true;
	});
	$effect(() => {
		if (expandNonce > 0) collapsed = false;
	});

	// Result pane inside the body — expanded by default once a report
	// arrives so the tester sees output the moment a run finishes.
	let expanded = $state<boolean>(true);
	let bodyTab = $state<'json' | 'raw'>('json');

	const modePillClass = $derived.by(() => {
		if (test.mode === 'http') return 'pill-http';
		if (test.mode === 'command') return 'pill-cmd';
		return 'pill-idle';
	});

	// Consolidated error surface — covers exec_error (network / timeout
	// / command not found / pre_script hard error) AND thrown scripts.
	// Verdict stays manual (plan §7); banner is info, not auto-Failed.
	const testErr = $derived.by(() => {
		if (report?.exec_error) {
			return {
				stage: report.exec_error.stage,
				reason: report.exec_error.reason,
			};
		}
		if (report?.pre_script?.threw) {
			return {
				stage: 'pre_script threw',
				reason: report.pre_script.err ?? '',
			};
		}
		if (report?.post_script?.threw) {
			return {
				stage: 'post_script threw',
				reason: report.post_script.err ?? '',
			};
		}
		return null;
	});

	const statusChip = $derived.by(() => {
		if (running) return { cls: 'chip-run', text: 'running' };
		if (testErr) return { cls: 'chip-fail', text: testErr.stage };
		if (report?.http || report?.command) return { cls: 'chip-idle', text: 'done' };
		return { cls: 'chip-idle', text: 'idle' };
	});

	const verdictValue = $derived(verdict?.value ?? '');
	const verdictNote = $derived(verdict?.note ?? '');

	// Debounce note edits so we don't spam SetVerdict.
	let noteDraft = $state<string>('');
	$effect(() => {
		noteDraft = verdictNote;
	});
	let noteTimer: number | null = null;
	function scheduleNote() {
		if (noteTimer !== null) clearTimeout(noteTimer);
		noteTimer = setTimeout(() => {
			onVerdict(verdictValue, noteDraft);
			noteTimer = null;
		}, 300) as unknown as number;
	}

	function setVerdict(v: string) {
		const next = verdictValue === v ? '' : v;
		onVerdict(next, next === '' ? '' : noteDraft);
	}

	function fmtHeaders(h: Record<string, string[]> | undefined): string {
		if (!h) return '';
		return Object.entries(h)
			.map(([k, vs]) => `${k}: ${vs.join(', ')}`)
			.join('\n');
	}
</script>

<article class="pv-card">
	<header class="flex items-center gap-2 flex-wrap">
		<button
			class="btn-mini"
			onclick={() => (collapsed = !collapsed)}
			title={collapsed ? 'Buka detail' : 'Tutup detail'}
			aria-label={collapsed ? 'Expand test' : 'Collapse test'}
		>
			{collapsed ? '▸' : '▾'}
		</button>
		<span class="font-mono text-[12px] font-semibold text-[var(--color-ink)]">{test.id}</span>
		<span class={modePillClass}>{test.mode || '?'}</span>
		<span class="text-[13px] font-medium truncate">{test.name}</span>
		{#if test.module}
			<span class="ml-2 font-mono text-[10.5px] text-[var(--color-faint)]">{test.module}</span>
		{/if}
		{#if collapsed && verdictValue !== ''}
			<span
				class={verdictValue === 'pass'
					? 'chip-pass'
					: verdictValue === 'failed'
						? 'chip-fail'
						: 'chip-skip'}
			>
				{verdictValue}
			</span>
		{/if}
		<span class="ml-auto {statusChip.cls}">{statusChip.text}</span>
		<button class="btn-run" onclick={onRun} disabled={running}>
			▶ Run
		</button>
		<button class="btn-ghost" onclick={onRunFrom} disabled={running} title="Run from here">
			Run from
		</button>
	</header>

	{#if !collapsed}
	<div class="mt-2 space-y-2">
		{#if test.description}
			<p class="pv-desc">{test.description}</p>
		{/if}
		{#if test.expected}
			<div class="grid grid-cols-[84px_1fr] gap-2 items-start">
				<span class="pv-label pt-0.5">Diharapkan</span>
				<p class="pv-expected">{test.expected}</p>
			</div>
		{/if}

		<!-- Actual result — expanded by default once a run has produced
		     one; the pre containers are vertically resizable so the tester
		     can drag them larger without losing the row header/verdict. -->
		<div>
			<button
				class="text-[11.5px] font-mono uppercase tracking-wider text-[var(--color-dim)] hover:text-[var(--color-ink)]"
				onclick={() => (expanded = !expanded)}
			>
				Hasil aktual {expanded ? '▾' : '▸'}
				{#if report?.duration_ms != null}
					<span class="ml-2 text-[10.5px] text-[var(--color-faint)]"
						>{report.duration_ms}ms</span
					>
				{/if}
				<span class="ml-2 text-[10px] text-[var(--color-faint)] italic">
					(drag sudut kanan-bawah panel untuk resize)
				</span>
			</button>
			{#if expanded}
				<div class="mt-2 space-y-2">
					{#if !report}
						<p class="text-[12px] text-[var(--color-faint)]">Belum di-run.</p>
					{:else if testErr}
						<div
							class="rounded-md border border-[var(--color-fail)] bg-[var(--color-fail-bg)] p-2.5"
						>
							<p class="text-[12px] font-mono text-[var(--color-fail)]">
								Exec error · {testErr.stage}
							</p>
							<p class="mt-1 text-[12px]">{testErr.reason}</p>
							<p class="mt-1 text-[11px] text-[var(--color-dim)] italic">
								Verdict tetap manual — kasih Pass / Failed / Skip di bawah.
							</p>
						</div>
					{:else if report.http}
						<div class="text-[11.5px] font-mono text-[var(--color-dim)]">
							{report.http.status}
							{report.http.status_text} · {report.http.duration_ms}ms
						</div>
						<div class="flex items-center gap-1">
							<button
								class="rounded px-2 py-0.5 text-[11px] font-mono uppercase tracking-wider {bodyTab ===
								'json'
									? 'bg-[var(--color-surface)] border border-[var(--color-border)]'
									: 'text-[var(--color-dim)]'}"
								onclick={() => (bodyTab = 'json')}
								disabled={report.http.json == null}>JSON</button
							>
							<button
								class="rounded px-2 py-0.5 text-[11px] font-mono uppercase tracking-wider {bodyTab ===
								'raw'
									? 'bg-[var(--color-surface)] border border-[var(--color-border)]'
									: 'text-[var(--color-dim)]'}"
								onclick={() => (bodyTab = 'raw')}>Body</button
							>
						</div>
						{#if bodyTab === 'json' && report.http.json != null}
							<pre class="result-pane whitespace-pre-wrap">{JSON.stringify(
									report.http.json,
									null,
									2,
								)}</pre>
						{:else}
							<pre class="result-pane whitespace-pre-wrap">{report.http.body ||
									'(empty)'}</pre>
						{/if}
						<details class="text-[11.5px]">
							<summary class="cursor-pointer text-[var(--color-dim)]">Headers</summary>
							<pre class="result-pane whitespace-pre-wrap mt-1" style="height: 120px;">{fmtHeaders(
									report.http.headers,
								)}</pre>
						</details>
					{:else if report.command}
						<div class="text-[11.5px] font-mono text-[var(--color-dim)]">
							exit {report.command.exit_code} · {report.command.duration_ms}ms
						</div>
						{#if report.command.stdout}
							<div>
								<p class="pv-label">stdout</p>
								<pre class="result-pane whitespace-pre-wrap mt-1">{report.command
										.stdout}</pre>
							</div>
						{/if}
						{#if report.command.stderr}
							<div>
								<p class="pv-label">stderr</p>
								<pre class="result-pane-fail whitespace-pre-wrap mt-1">{report.command
										.stderr}</pre>
							</div>
						{/if}
					{/if}
				</div>
			{/if}
		</div>

		<!-- Verdict selector. -->
		<div class="mt-2 flex flex-wrap items-center gap-2">
			<span class="pv-label">Verdict</span>
			<button
				class="{verdictValue === 'pass' ? 'chip-pass' : 'chip-idle'}"
				onclick={() => setVerdict('pass')}
				title="Pass">Pass</button
			>
			<button
				class="{verdictValue === 'failed' ? 'chip-fail' : 'chip-idle'}"
				onclick={() => setVerdict('failed')}
				title="Failed">Failed</button
			>
			<button
				class="{verdictValue === 'skip' ? 'chip-skip' : 'chip-idle'}"
				onclick={() => setVerdict('skip')}
				title="Skip">Skip</button
			>
			{#if verdictValue === ''}
				<span class="text-[11px] font-mono text-[var(--color-faint)]">belum dinilai</span>
			{/if}
		</div>
		{#if verdictValue !== ''}
			<textarea
				bind:value={noteDraft}
				oninput={scheduleNote}
				placeholder="Catatan (opsional)"
				class="w-full mt-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
				rows="2"
			></textarea>
		{/if}
	</div>
	{/if}
</article>
