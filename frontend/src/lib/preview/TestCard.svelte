<script lang="ts">
	import type { Test } from '$lib/bindings/github.com/alphanusa/uatron';

	let { test }: { test: Test } = $props();

	const modePillClass = $derived.by(() => {
		if (test.mode === 'http') return 'pill-http';
		if (test.mode === 'command') return 'pill-cmd';
		return 'pill-idle';
	});

	const paramNames = $derived.by(() => {
		if (!test.params) return [] as string[];
		return Object.keys(test.params);
	});
</script>

<article class="pv-card">
	<header class="flex items-center gap-2">
		<span class="font-mono text-[12px] font-semibold text-[var(--color-ink)]">{test.id}</span>
		<span class={modePillClass}>{test.mode || '?'}</span>
		<span class="text-[13px] font-medium truncate">{test.name}</span>
		{#if test.module}
			<span class="ml-auto font-mono text-[10.5px] text-[var(--color-faint)]">{test.module}</span>
		{/if}
	</header>

	<div class="mt-2 space-y-2">
		{#if test.description}
			<p class="pv-desc">{test.description}</p>
		{/if}

		{#if test.preconditions?.length}
			<div class="grid grid-cols-[84px_1fr] gap-2 items-start">
				<span class="pv-label pt-0.5">Prasyarat</span>
				<ul class="text-[12.5px] leading-relaxed list-disc pl-4 space-y-0.5">
					{#each test.preconditions as p, i (i)}
						<li>{p}</li>
					{/each}
				</ul>
			</div>
		{/if}

		{#if test.steps?.length}
			<div class="grid grid-cols-[84px_1fr] gap-2 items-start">
				<span class="pv-label pt-0.5">Langkah</span>
				<p class="text-[12.5px] leading-relaxed">{test.steps.join(' · ')}</p>
			</div>
		{/if}

		{#if test.expected}
			<div class="grid grid-cols-[84px_1fr] gap-2 items-start">
				<span class="pv-label pt-0.5">Diharapkan</span>
				<p class="pv-expected">{test.expected}</p>
			</div>
		{/if}

		{#if paramNames.length}
			<div class="grid grid-cols-[84px_1fr] gap-2 items-center">
				<span class="pv-label">Params</span>
				<div class="flex flex-wrap gap-1">
					{#each paramNames as name (name)}
						<span class="pill-param">{name}</span>
					{/each}
				</div>
			</div>
		{/if}
	</div>
</article>
