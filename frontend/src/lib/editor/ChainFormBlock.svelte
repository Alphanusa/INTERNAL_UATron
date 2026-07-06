<script lang="ts">
	import type { Chain } from '$lib/bindings/github.com/alphanusa/uatron';
	import TestFormBlock from './TestFormBlock.svelte';

	let {
		chain,
		ci,
		canDelete,
		collapseNonce = 0,
		expandNonce = 0,
		onChainPatch,
		onDeleteChain,
		onAddTest,
		onDeleteTest,
		onOpenSnippetPalette,
		onPatch,
		onModeSwitch,
		onSaveSnippet,
	}: {
		chain: Chain;
		ci: number;
		canDelete: boolean;
		// Bumped by the FormEditor toolbar; also forwarded to each
		// TestFormBlock so a single click collapses both the chain
		// wrapper and every test inside it.
		collapseNonce?: number;
		expandNonce?: number;
		onChainPatch: (ci: number, subPath: string, value: unknown) => Promise<void>;
		onDeleteChain: (ci: number) => Promise<void>;
		onAddTest: (ci: number, id: string, name: string) => Promise<void>;
		onDeleteTest: (ci: number, ti: number) => Promise<void>;
		onOpenSnippetPalette: (ci: number) => Promise<void>;
		onPatch: (
			ci: number,
			ti: number,
			subPath: string,
			value: unknown,
		) => Promise<void>;
		onModeSwitch: (ci: number, ti: number, newMode: string) => Promise<void>;
		onSaveSnippet: (ci: number, ti: number) => Promise<void>;
	} = $props();

	let dirty = $state<Record<string, unknown>>({});
	let timers = $state<Record<string, number>>({});
	let collapsed = $state<boolean>(false);

	$effect(() => {
		if (collapseNonce > 0) collapsed = true;
	});
	$effect(() => {
		if (expandNonce > 0) collapsed = false;
	});

	function cValue(subPath: string, fallback: unknown): unknown {
		if (subPath in dirty) return dirty[subPath];
		const parts = subPath.split('.');
		let node: unknown = chain;
		for (const p of parts) {
			if (node == null || typeof node !== 'object') return fallback;
			node = (node as Record<string, unknown>)[p];
		}
		return node ?? fallback;
	}

	$effect(() => {
		const keys = Object.keys(dirty);
		if (!keys.length) return;
		let changed = false;
		const next: Record<string, unknown> = {};
		for (const k of keys) {
			const parts = k.split('.');
			let node: unknown = chain;
			for (const p of parts) {
				if (node == null || typeof node !== 'object') {
					node = undefined;
					break;
				}
				node = (node as Record<string, unknown>)[p];
			}
			if (JSON.stringify(node) === JSON.stringify(dirty[k])) {
				changed = true;
				continue;
			}
			next[k] = dirty[k];
		}
		if (changed) dirty = next;
	});

	function cSchedule(subPath: string, value: unknown, delay = 300) {
		dirty = { ...dirty, [subPath]: value };
		const prev = timers[subPath];
		if (prev !== undefined) clearTimeout(prev);
		timers = {
			...timers,
			[subPath]: setTimeout(() => {
				void onChainPatch(ci, subPath, value);
				timers = Object.fromEntries(
					Object.entries(timers).filter(([k]) => k !== subPath),
				);
			}, delay) as unknown as number,
		};
	}

	async function handleAddTest() {
		const name = window.prompt('Nama test:', 'New test');
		if (name === null) return;
		await onAddTest(ci, '', name.trim());
	}
	async function handleDeleteChain() {
		if (!canDelete) {
			window.alert('Tidak bisa menghapus chain terakhir.');
			return;
		}
		if (!window.confirm(`Hapus chain "${chain.name}"?`)) return;
		await onDeleteChain(ci);
	}
</script>

<section class="fe-chain">
	<header class="fe-chain-head">
		<button
			class="btn-mini"
			onclick={() => (collapsed = !collapsed)}
			title={collapsed ? 'Buka chain' : 'Tutup chain'}
			aria-label={collapsed ? 'Expand chain' : 'Collapse chain'}
		>
			{collapsed ? '▸' : '▾'}
		</button>
		<span class="fe-chain-badge">Chain {ci + 1}</span>
		<input
			id="fm-chain-{ci}-name"
			type="text"
			class="fe-input flex-1"
			value={String(cValue('name', ''))}
			placeholder="Nama chain"
			oninput={(e) => cSchedule('name', (e.currentTarget as HTMLInputElement).value)}
		/>
		<span class="text-[10.5px] font-mono text-[var(--color-faint)]">
			{chain.tests?.length ?? 0} test
		</span>
		<div class="ml-auto flex items-center gap-1">
			<button
				class="btn-mini"
				onclick={() => void onOpenSnippetPalette(ci)}
				title="Buka palette snippet">Snippet</button
			>
			<button class="btn-mini" onclick={handleAddTest} title="Tambah test">+ Test</button>
			<button
				class="btn-mini-danger"
				onclick={handleDeleteChain}
				disabled={!canDelete}
				title="Hapus chain">× Chain</button
			>
		</div>
	</header>

	{#if !collapsed}
		<div>
			{#if !chain.tests || !chain.tests.length}
				<div class="px-3 py-6 text-center text-[12.5px] text-[var(--color-faint)]">
					Belum ada test di chain ini. Tekan <strong>+ Test</strong> untuk memulai.
				</div>
			{:else}
				{#each chain.tests as test, ti (ti + ':' + test.id)}
					<TestFormBlock
						{test}
						{ci}
						{ti}
						{collapseNonce}
						{expandNonce}
						{onPatch}
						{onModeSwitch}
						onDelete={onDeleteTest}
						{onSaveSnippet}
					/>
				{/each}
			{/if}
		</div>
	{/if}
</section>
