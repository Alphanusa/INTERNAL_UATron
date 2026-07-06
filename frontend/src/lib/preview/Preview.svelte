<script lang="ts">
	import type { Config } from '$lib/bindings/github.com/alphanusa/uatron';
	import ChainSection from './ChainSection.svelte';

	let { model }: { model: Config | null | undefined } = $props();

	const totalTests = $derived.by(() => {
		if (!model?.chains) return 0;
		let n = 0;
		for (const c of model.chains) n += c.tests?.length ?? 0;
		return n;
	});
</script>

{#if !model}
	<div class="flex h-full items-center justify-center p-8">
		<div class="max-w-md text-center">
			<p class="pv-eyebrow">UATron</p>
			<h1 class="pv-title mt-1">Dokumen belum dimuat</h1>
			<p class="mt-3 text-[13px] text-[var(--color-dim)]">
				Klik <b>Load</b> di atas untuk memuat file <code class="font-mono">uat.yml</code>,
				lalu Preview akan menampilkan dokumen ter-render (chain → test → prasyarat, langkah, diharapkan).
			</p>
		</div>
	</div>
{:else}
	<div class="mx-auto max-w-4xl px-6 py-6">
		<header>
			<p class="pv-eyebrow">UAT Document</p>
			<h1 class="pv-title mt-1">{model.name || '(tanpa nama)'}</h1>
			<div class="pv-meta">
				<span class="pv-chip">v{model.version || '?'}</span>
				<span class="pv-chip">{model.chains?.length ?? 0} skenario</span>
				<span class="pv-chip">{totalTests} test</span>
			</div>
		</header>

		{#each model.chains ?? [] as chain, i (i)}
			<ChainSection {chain} index={i} />
		{/each}
	</div>
{/if}
