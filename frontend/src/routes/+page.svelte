<script lang="ts">
	import { onMount } from 'svelte';
	import { AppService, type LoadResult, type Test } from '$lib/bindings/github.com/alphanusa/uatron';

	let backend = $state<string>('...');
	let backendOk = $state<boolean>(false);
	let path = $state<string>('docs/uat.yml');
	let result = $state<LoadResult | null>(null);
	let loading = $state<boolean>(false);
	let callError = $state<string>('');

	onMount(async () => {
		try {
			backend = await AppService.Ping();
			backendOk = backend === 'pong';
		} catch (e) {
			backend = 'unreachable';
			backendOk = false;
			console.error(e);
		}
	});

	async function load() {
		loading = true;
		callError = '';
		try {
			result = await AppService.LoadYAML(path);
			// Log for Step 1 Cek #4: prove Source() round-trips comments.
			if (result?.source) {
				console.log('[UATron] Source() length =', result.source.length);
				console.log('[UATron] Source() preview:\n' + result.source.slice(0, 400));
			}
		} catch (e) {
			callError = String(e);
			result = null;
		} finally {
			loading = false;
		}
	}

	function modeChipClass(mode: string): string {
		if (mode === 'http') return 'bg-[var(--color-http-bg)] text-[var(--color-http)]';
		if (mode === 'command') return 'bg-[var(--color-cmd-bg)] text-[var(--color-cmd)]';
		return 'bg-[var(--color-idle-bg)] text-[var(--color-idle)]';
	}

	function testCount(chains: LoadResult['model'] extends { chains: infer C } ? C : never): number {
		let n = 0;
		if (!Array.isArray(chains)) return 0;
		for (const c of chains) n += c.tests?.length ?? 0;
		return n;
	}
</script>

<div class="flex h-screen flex-col bg-[var(--color-surface)] text-[var(--color-ink)] font-sans">
	<!-- Top bar -->
	<header class="flex items-center gap-4 border-b border-[var(--color-border)] px-4 py-2.5 shrink-0">
		<div class="flex items-center gap-2">
			<div class="h-6 w-6 rounded-md bg-[var(--color-accent)] grid place-items-center">
				<span class="text-white text-[11px] font-semibold tracking-tight">UA</span>
			</div>
			<span class="font-mono text-[15px] font-semibold">
				UA<span class="text-[var(--color-accent)]">Tron</span>
			</span>
		</div>
		<span class="text-[11px] font-mono text-[var(--color-faint)] pl-3 border-l border-[var(--color-border)]">
			Step 0 / 1 shell
		</span>
		<div class="ml-auto flex items-center gap-2 text-[11.5px] font-mono {backendOk ? 'text-[var(--color-pass)]' : 'text-[var(--color-fail)]'}">
			<span class="h-1.5 w-1.5 rounded-full {backendOk ? 'bg-[var(--color-pass)]' : 'bg-[var(--color-fail)]'}"></span>
			backend: {backend}
		</div>
	</header>

	<!-- Load bar -->
	<div class="flex items-center gap-2 border-b border-[var(--color-border)] px-4 py-2.5 bg-[var(--color-surface-alt)]">
		<label class="text-[11px] font-mono uppercase tracking-wider text-[var(--color-dim)]">uat.yml</label>
		<input
			type="text"
			bind:value={path}
			class="flex-1 rounded-md border border-[var(--color-border)] bg-white px-2.5 py-1.5 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
			placeholder="docs/uat.yml"
			onkeydown={(e) => { if (e.key === 'Enter') load(); }}
		/>
		<button
			class="rounded-md bg-[var(--color-accent)] px-3 py-1.5 text-[12.5px] font-medium text-white hover:brightness-110 disabled:opacity-50"
			onclick={load}
			disabled={loading}
		>
			{loading ? 'Loading…' : 'Load'}
		</button>
	</div>

	<!-- Main area -->
	<main class="flex-1 min-h-0 grid grid-cols-[minmax(320px,40%)_1fr] overflow-hidden">
		<!-- Left: summary -->
		<section class="border-r border-[var(--color-border)] overflow-auto p-4">
			{#if callError}
				<div class="rounded-md border border-[var(--color-fail)] bg-[var(--color-fail-bg)] p-3">
					<p class="text-[12px] font-medium text-[var(--color-fail)]">Call gagal</p>
					<pre class="mt-2 text-[11.5px] font-mono whitespace-pre-wrap">{callError}</pre>
				</div>
			{:else if !result}
				<p class="text-[12.5px] text-[var(--color-dim)]">Klik <b>Load</b> untuk memuat {path}.</p>
			{:else if result.error}
				<div class="rounded-md border border-[var(--color-fail)] bg-[var(--color-fail-bg)] p-3">
					<p class="text-[12px] font-medium text-[var(--color-fail)]">Parse error</p>
					<p class="mt-1 font-mono text-[11.5px]">{result.error.path}:{result.error.line}:{result.error.col}</p>
					<p class="mt-1 text-[12px]">{result.error.reason}</p>
					{#if result.error.annotated}
						<pre class="mt-2 overflow-auto rounded bg-white/70 p-2 text-[11px] font-mono">{result.error.annotated}</pre>
					{/if}
				</div>
			{:else if result.model}
				<h1 class="text-[15px] font-semibold">{result.model.name || '(no name)'}</h1>
				<p class="mt-0.5 text-[11.5px] font-mono text-[var(--color-faint)]">
					version {result.model.version || '?'} · {result.model.chains?.length ?? 0} chain · {testCount(result.model.chains)} test
				</p>
				<div class="mt-4 space-y-4">
					{#each result.model.chains ?? [] as chain, ci (ci)}
						<div class="rounded-md border border-[var(--color-border)] p-3">
							<p class="text-[12px] font-mono text-[var(--color-dim)]">chain #{ci + 1}</p>
							<p class="mt-0.5 text-[13.5px] font-medium">{chain.name}</p>
							<ul class="mt-2 space-y-1">
								{#each chain.tests ?? [] as t (t.id)}
									<li class="flex items-center gap-2 text-[12px]">
										<span class="font-mono text-[var(--color-faint)]">{t.id}</span>
										<span class="flex-1 truncate">{t.name}</span>
										<span class="rounded px-1.5 py-0.5 text-[10.5px] font-mono {modeChipClass(t.mode)}">{t.mode || '?'}</span>
									</li>
								{/each}
							</ul>
						</div>
					{/each}
				</div>
			{/if}
		</section>

		<!-- Right: lint + details -->
		<section class="overflow-auto p-4 bg-[var(--color-surface-alt)]">
			<h2 class="text-[10.5px] font-mono uppercase tracking-wider text-[var(--color-dim)]">Lint</h2>
			{#if result?.lint?.length}
				<ul class="mt-2 space-y-1.5">
					{#each result.lint as iss, i (i)}
						<li class="rounded-md border border-[var(--color-border)] bg-white p-2.5 text-[12px]">
							<div class="flex items-center gap-2">
								<span class="rounded px-1.5 py-0.5 text-[10.5px] font-mono {iss.severity === 'error' ? 'bg-[var(--color-fail-bg)] text-[var(--color-fail)]' : 'bg-[var(--color-run-bg,#F6EDD8)] text-[#B0781C]'}">{iss.severity}</span>
								<span class="font-mono text-[11px] text-[var(--color-dim)]">{iss.rule}</span>
								<span class="ml-auto font-mono text-[11px] text-[var(--color-faint)]">L{iss.line}:{iss.col}</span>
							</div>
							<p class="mt-1">{iss.message}</p>
							{#if iss.path}
								<p class="mt-0.5 font-mono text-[10.5px] text-[var(--color-faint)]">{iss.path}</p>
							{/if}
						</li>
					{/each}
				</ul>
			{:else if result && !result.error}
				<p class="mt-2 text-[12px] text-[var(--color-dim)]">Tidak ada issue.</p>
			{:else}
				<p class="mt-2 text-[12px] text-[var(--color-faint)]">—</p>
			{/if}

			{#if result?.source}
				<h2 class="mt-6 text-[10.5px] font-mono uppercase tracking-wider text-[var(--color-dim)]">Source (roundtrip)</h2>
				<pre class="mt-2 max-h-64 overflow-auto rounded-md border border-[var(--color-border)] bg-white p-2.5 text-[11px] font-mono whitespace-pre-wrap">{result.source}</pre>
			{/if}
		</section>
	</main>
</div>
