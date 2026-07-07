<script lang="ts">
	import type { SnippetView } from '$lib/bindings/github.com/alphanusa/uatron';
	import * as Dialog from '$lib/components/ui/dialog/index.js';

	// Modal palette showing saved snippets. Parent controls the snippet
	// list + mutations; palette is pure display + callback surface.
	let {
		snippets,
		onClose,
		onInsert,
		onDelete,
	}: {
		snippets: SnippetView[];
		onClose: () => void;
		onInsert: (id: string) => void;
		onDelete: (id: string) => void;
	} = $props();

	function fmtDate(iso: string): string {
		const d = new Date(iso);
		if (Number.isNaN(d.valueOf())) return '';
		const pad = (n: number) => String(n).padStart(2, '0');
		return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
	}

	let open = $state(true);

	function handleOpenChange(v: boolean) {
		if (!v) {
			open = false;
			onClose();
		}
	}
</script>

<Dialog.Root bind:open onOpenChange={handleOpenChange}>
	<Dialog.Content
		class="flex h-[480px] max-h-full w-[540px] max-w-full flex-col overflow-hidden p-0 sm:max-w-[540px]"
		showCloseButton={false}
	>
		<Dialog.Header
			class="flex flex-row items-center gap-2 border-b border-[var(--color-border)] px-4 py-3"
		>
			<span class="pv-eyebrow">Snippet Palette</span>
			<Dialog.Title class="sr-only">Snippet Palette</Dialog.Title>
			<Dialog.Description class="sr-only">Sisipkan snippet ke chain aktif.</Dialog.Description>
			<span class="ml-auto font-mono text-[11.5px] text-[var(--color-faint)]"
				>{snippets.length} snippet</span
			>
			<button class="btn-ghost" onclick={() => handleOpenChange(false)} title="Tutup">×</button>
		</Dialog.Header>

		<div class="min-h-0 flex-1 space-y-2 overflow-auto p-3">
			{#if !snippets.length}
				<p class="pt-8 text-center text-[13px] text-[var(--color-faint)]">
					Belum ada snippet. Simpan test lewat tombol <strong>Save snippet</strong> di Form
					editor.
				</p>
			{:else}
				{#each snippets as s (s.id)}
					<div
						class="space-y-1 rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-2.5"
					>
						<div class="flex items-center gap-2">
							<span class="text-[13px] font-semibold">{s.name}</span>
							<span class="ml-auto font-mono text-[10.5px] text-[var(--color-faint)]"
								>{fmtDate(s.created_at)}</span
							>
						</div>
						{#if s.description}
							<p class="text-[12px] text-[var(--color-dim)]">{s.description}</p>
						{/if}
						<div class="flex items-center gap-1 pt-1">
							<button class="btn-run" onclick={() => onInsert(s.id)}>Insert</button>
							<button
								class="btn-ghost ml-auto"
								onclick={() => onDelete(s.id)}
								title="Hapus snippet">Delete</button
							>
						</div>
					</div>
				{/each}
			{/if}
		</div>
	</Dialog.Content>
</Dialog.Root>
