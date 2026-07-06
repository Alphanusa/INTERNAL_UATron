<script lang="ts">
	import type { Chain } from '$lib/bindings/github.com/alphanusa/uatron';
	import TestCard from './TestCard.svelte';

	let { chain, index }: { chain: Chain; index: number } = $props();

	const paramNames = $derived.by(() => {
		if (!chain.params) return [] as string[];
		return Object.keys(chain.params);
	});
</script>

<section class="mt-6 first:mt-0">
	<header class="flex items-center gap-3">
		<span class="pv-sn">Skenario {index + 1}</span>
		<h2 class="pv-sname">{chain.name || '(tanpa nama)'}</h2>
		<hr class="pv-rule" />
	</header>

	{#if paramNames.length}
		<div class="mt-2 flex items-center gap-2">
			<span class="pv-label">Chain params</span>
			<div class="flex flex-wrap gap-1">
				{#each paramNames as name (name)}
					<span class="pill-chain-param">{name}</span>
				{/each}
			</div>
		</div>
	{/if}

	<div class="mt-3 space-y-2.5">
		{#each chain.tests ?? [] as t (t.id)}
			<TestCard test={t} />
		{/each}
	</div>
</section>
