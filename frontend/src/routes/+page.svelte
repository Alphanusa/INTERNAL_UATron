<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	// eslint-disable-next-line @typescript-eslint/ban-ts-comment
	// @ts-ignore: types provided by the wails runtime.
	import { Events } from '@wailsio/runtime';
	import { AppService, type LoadResult } from '$lib/bindings/github.com/alphanusa/uatron';
	import Preview from '$lib/preview/Preview.svelte';

	let backend = $state<string>('...');
	let backendOk = $state<boolean>(false);
	let path = $state<string>('docs/uat.yml');
	let result = $state<LoadResult | null>(null);
	let lastValidResult = $state<LoadResult | null>(null); // keeps Preview stable during transient parse errors
	let loading = $state<boolean>(false);
	let callError = $state<string>('');

	let drawerOpen = $state<boolean>(true);
	let activeTab = $state<'lint' | 'source' | 'error'>('lint');
	let watching = $state<boolean>(false);

	let unsubChanged: (() => void) | null = null;

	onMount(async () => {
		try {
			backend = await AppService.Ping();
			backendOk = backend === 'pong';
		} catch (e) {
			backend = 'unreachable';
			backendOk = false;
			console.error(e);
		}
		// Subscribe once; the handler always uses the current `path` value
		// (Svelte 5 closures see the reactive $state variable, not a snapshot).
		unsubChanged = Events.On(
			'uat:changed',
			(ev: { data?: unknown }) => {
				console.log('[UATron] uat:changed', ev?.data);
				void load({ silent: true });
			},
		) as unknown as () => void;
	});

	onDestroy(() => {
		if (unsubChanged) {
			try { unsubChanged(); } catch { /* noop */ }
		}
		void AppService.UnwatchYAML().catch(() => {});
	});

	async function load(opts: { silent?: boolean } = {}) {
		if (!opts.silent) loading = true;
		callError = '';
		try {
			const r = await AppService.LoadYAML(path);
			result = r;
			if (r?.model && !r.error) {
				lastValidResult = r;
			}
			if (r?.source) {
				console.log('[UATron] Source() length =', r.source.length);
			}
			// Rearm the watcher on the current path (first-load or path change).
			try {
				await AppService.WatchYAML(path);
				watching = true;
			} catch (werr) {
				console.warn('[UATron] WatchYAML failed', werr);
				watching = false;
			}
		} catch (e) {
			callError = String(e);
			result = null;
		} finally {
			loading = false;
		}
	}

	// Auto-switch to Error tab when a parse error appears; back to Lint
	// when it clears.
	$effect(() => {
		if (result?.error) activeTab = 'error';
		else if (activeTab === 'error') activeTab = 'lint';
	});

	const lintCount = $derived(result?.lint?.length ?? 0);
	const hasError = $derived(!!result?.error);

	// Preview shows the last known-good model — otherwise a transient
	// parse error (e.g. mid-edit) would wipe the Preview.
	const previewModel = $derived(result?.model ?? lastValidResult?.model ?? null);
</script>

<div class="flex h-screen flex-col bg-[var(--color-surface)] text-[var(--color-ink)] font-sans">
	<!-- Top bar -->
	<header
		class="flex items-center gap-4 border-b border-[var(--color-border)] px-4 py-2.5 shrink-0"
	>
		<div class="flex items-center gap-2">
			<div class="h-6 w-6 rounded-md bg-[var(--color-accent)] grid place-items-center">
				<span class="text-white text-[11px] font-semibold tracking-tight">UA</span>
			</div>
			<span class="font-mono text-[15px] font-semibold">
				UA<span class="text-[var(--color-accent)]">Tron</span>
			</span>
		</div>
		<span
			class="text-[11px] font-mono text-[var(--color-faint)] pl-3 border-l border-[var(--color-border)]"
		>
			Step 0 / 1 / 2 shell
		</span>
		<div
			class="ml-auto flex items-center gap-2 text-[11.5px] font-mono {backendOk
				? 'text-[var(--color-pass)]'
				: 'text-[var(--color-fail)]'}"
		>
			<span
				class="h-1.5 w-1.5 rounded-full {backendOk
					? 'bg-[var(--color-pass)]'
					: 'bg-[var(--color-fail)]'}"
			></span>
			backend: {backend}
		</div>
	</header>

	<!-- Load bar -->
	<div
		class="flex items-center gap-2 border-b border-[var(--color-border)] px-4 py-2.5 bg-[var(--color-surface-alt)]"
	>
		<label
			for="uat-path"
			class="text-[11px] font-mono uppercase tracking-wider text-[var(--color-dim)]">uat.yml</label
		>
		<input
			id="uat-path"
			type="text"
			bind:value={path}
			class="flex-1 rounded-md border border-[var(--color-border)] bg-white px-2.5 py-1.5 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
			placeholder="docs/uat.yml"
			onkeydown={(e) => {
				if (e.key === 'Enter') load();
			}}
		/>
		<button
			class="rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-[12.5px] font-medium text-white hover:brightness-110 disabled:opacity-50"
			onclick={() => load()}
			disabled={loading}
		>
			{loading ? 'Loading…' : 'Load'}
		</button>
		<span
			class="ml-2 flex items-center gap-1.5 text-[11px] font-mono {watching
				? 'text-[var(--color-pass)]'
				: 'text-[var(--color-faint)]'}"
			title={watching
				? 'File watcher aktif; ubah file dan Preview refresh otomatis.'
				: 'File tidak sedang di-watch.'}
		>
			<span
				class="h-1.5 w-1.5 rounded-full {watching
					? 'bg-[var(--color-pass)]'
					: 'bg-[var(--color-faint)]'}"
			></span>
			watching: {watching ? '✓' : '✗'}
		</span>
	</div>

	<!-- Preview area -->
	<main class="flex-1 min-h-0 overflow-auto bg-[var(--color-surface)]">
		{#if callError}
			<div class="p-4">
				<div class="rounded-md border border-[var(--color-fail)] bg-[var(--color-fail-bg)] p-3">
					<p class="text-[12px] font-medium text-[var(--color-fail)]">Call gagal</p>
					<pre class="mt-2 text-[11.5px] font-mono whitespace-pre-wrap">{callError}</pre>
				</div>
			</div>
		{:else}
			<Preview model={previewModel} />
		{/if}
	</main>

	<!-- Drawer -->
	<section
		class="border-t border-[var(--color-border)] bg-[var(--color-surface-alt)] flex flex-col"
		style="height: {drawerOpen ? '220px' : '36px'};"
	>
		<div class="flex items-center gap-1 border-b border-[var(--color-border)] px-3 h-9 shrink-0">
			<button
				class="rounded px-2 py-1 text-[11.5px] font-mono uppercase tracking-wider {activeTab ===
				'lint'
					? 'bg-white text-[var(--color-ink)] border border-[var(--color-border)]'
					: 'text-[var(--color-dim)] hover:text-[var(--color-ink)]'}"
				onclick={() => {
					activeTab = 'lint';
					drawerOpen = true;
				}}
			>
				Lint
				{#if lintCount > 0}
					<span
						class="ml-1 rounded-full bg-[var(--color-fail-bg)] px-1.5 text-[10px] text-[var(--color-fail)]"
						>{lintCount}</span
					>
				{/if}
			</button>
			<button
				class="rounded px-2 py-1 text-[11.5px] font-mono uppercase tracking-wider {activeTab ===
				'source'
					? 'bg-white text-[var(--color-ink)] border border-[var(--color-border)]'
					: 'text-[var(--color-dim)] hover:text-[var(--color-ink)]'}"
				onclick={() => {
					activeTab = 'source';
					drawerOpen = true;
				}}
			>
				Source
			</button>
			{#if hasError}
				<button
					class="rounded px-2 py-1 text-[11.5px] font-mono uppercase tracking-wider {activeTab ===
					'error'
						? 'bg-[var(--color-fail-bg)] text-[var(--color-fail)] border border-[var(--color-fail)]'
						: 'text-[var(--color-fail)] hover:brightness-90'}"
					onclick={() => {
						activeTab = 'error';
						drawerOpen = true;
					}}
				>
					Error
				</button>
			{/if}
			<button
				class="ml-auto rounded px-2 py-1 text-[11.5px] font-mono text-[var(--color-dim)] hover:text-[var(--color-ink)]"
				onclick={() => (drawerOpen = !drawerOpen)}
				title={drawerOpen ? 'Collapse drawer' : 'Expand drawer'}
			>
				{drawerOpen ? '▼' : '▲'}
			</button>
		</div>

		{#if drawerOpen}
			<div class="flex-1 overflow-auto p-3">
				{#if activeTab === 'lint'}
					{#if result?.lint?.length}
						<ul class="space-y-1.5">
							{#each result.lint as iss, i (i)}
								<li
									class="rounded-md border border-[var(--color-border)] bg-white p-2.5 text-[12px]"
								>
									<div class="flex items-center gap-2">
										<span
											class="rounded px-1.5 py-0.5 text-[10.5px] font-mono {iss.severity ===
											'error'
												? 'bg-[var(--color-fail-bg)] text-[var(--color-fail)]'
												: 'bg-[var(--color-run-bg)] text-[var(--color-run)]'}">{iss.severity}</span
										>
										<span class="font-mono text-[11px] text-[var(--color-dim)]">{iss.rule}</span>
										<span class="ml-auto font-mono text-[11px] text-[var(--color-faint)]"
											>L{iss.line}:{iss.col}</span
										>
									</div>
									<p class="mt-1">{iss.message}</p>
									{#if iss.path}
										<p class="mt-0.5 font-mono text-[10.5px] text-[var(--color-faint)]">
											{iss.path}
										</p>
									{/if}
								</li>
							{/each}
						</ul>
					{:else if result && !result.error}
						<p class="text-[12px] text-[var(--color-dim)]">Tidak ada issue.</p>
					{:else}
						<p class="text-[12px] text-[var(--color-faint)]">—</p>
					{/if}
				{:else if activeTab === 'source'}
					{#if result?.source}
						<pre
							class="rounded-md border border-[var(--color-border)] bg-white p-2.5 text-[11px] font-mono whitespace-pre-wrap">{result.source}</pre>
					{:else}
						<p class="text-[12px] text-[var(--color-faint)]">—</p>
					{/if}
				{:else if activeTab === 'error'}
					{#if result?.error}
						<div class="rounded-md border border-[var(--color-fail)] bg-[var(--color-fail-bg)] p-3">
							<p class="font-mono text-[11.5px]">
								{result.error.path}:{result.error.line}:{result.error.col}
							</p>
							<p class="mt-1 text-[12px]">{result.error.reason}</p>
							{#if result.error.annotated}
								<pre
									class="mt-2 overflow-auto rounded bg-white/70 p-2 text-[11px] font-mono">{result.error.annotated}</pre>
							{/if}
						</div>
					{/if}
				{/if}
			</div>
		{/if}
	</section>
</div>
