<script lang="ts">
	import type { Config } from '$lib/bindings/github.com/alphanusa/uatron';
	import ChainFormBlock from './ChainFormBlock.svelte';

	// Long-scroll ("WordPress-like") layout: every chain and every test
	// laid out inline with dividers instead of chain/test dropdowns.
	// Each ChainFormBlock owns its own dirty/debounce state; this file
	// is now just a container + Add Chain button.
	let {
		model,
		onPatch,
		onModeSwitch,
		onChainPatch,
		onAddChain,
		onDeleteChain,
		onAddTest,
		onDeleteTest,
		onSaveSnippet,
		onOpenSnippetPalette,
	}: {
		model: Config | null;
		onPatch: (
			ci: number,
			ti: number,
			subPath: string,
			value: unknown,
		) => Promise<void>;
		onModeSwitch: (ci: number, ti: number, newMode: string) => Promise<void>;
		onChainPatch: (ci: number, subPath: string, value: unknown) => Promise<void>;
		onAddChain: (name: string) => Promise<void>;
		onDeleteChain: (ci: number) => Promise<void>;
		onAddTest: (ci: number, id: string, name: string) => Promise<void>;
		onDeleteTest: (ci: number, ti: number) => Promise<void>;
		onSaveSnippet: (ci: number, ti: number) => Promise<void>;
		onOpenSnippetPalette: (ci: number) => Promise<void>;
	} = $props();

	async function handleAddChain() {
		const name = window.prompt('Nama chain baru:');
		if (!name) return;
		await onAddChain(name.trim());
	}

	// Collapse All / Expand All broadcast — child blocks (Chain +
	// Test) $effect on these nonces. Bump per click.
	let collapseNonce = $state<number>(0);
	let expandNonce = $state<number>(0);
	function collapseAll() {
		collapseNonce += 1;
	}
	function expandAll() {
		expandNonce += 1;
	}
</script>

{#if !model || !model.chains.length}
	<div class="h-full overflow-auto p-6 space-y-3">
		<p class="text-[13px] text-[var(--color-dim)] text-center">
			Belum ada chain. Buat chain dulu.
		</p>
		<div class="flex justify-center">
			<button class="btn-run" onclick={handleAddChain}>+ Chain</button>
		</div>
	</div>
{:else}
	<div class="h-full overflow-auto p-4 space-y-6">
		<div class="flex items-center justify-between">
			<div>
				<p class="pv-eyebrow">Form editor</p>
				<h2 class="text-[16px] font-semibold text-[var(--color-ink)]">
					{model.name || '(uat.yml)'}
				</h2>
				<p class="text-[11.5px] text-[var(--color-dim)]">
					{model.chains.length} chain · {model.chains.reduce(
						(sum, c) => sum + (c.tests?.length ?? 0),
						0,
					)} test
				</p>
			</div>
			<div class="flex items-center gap-1">
				<button class="btn-mini" onclick={collapseAll} title="Tutup semua"
					>⏶ Collapse all</button
				>
				<button class="btn-mini" onclick={expandAll} title="Buka semua">⏷ Expand all</button
				>
				<button class="btn-run ml-2" onclick={handleAddChain} title="Tambah chain baru"
					>+ Chain</button
				>
			</div>
		</div>

		{#each model.chains as chain, ci (ci)}
			<ChainFormBlock
				{chain}
				{ci}
				canDelete={model.chains.length > 1}
				{collapseNonce}
				{expandNonce}
				{onChainPatch}
				{onDeleteChain}
				{onAddTest}
				{onDeleteTest}
				{onOpenSnippetPalette}
				{onPatch}
				{onModeSwitch}
				{onSaveSnippet}
			/>
		{/each}

		<div class="pt-4 flex justify-center">
			<button class="btn-ghost" onclick={handleAddChain}>+ Chain baru</button>
		</div>
	</div>
{/if}
