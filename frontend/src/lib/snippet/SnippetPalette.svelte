<script lang="ts">
	import type { SnippetView } from '$lib/bindings/github.com/alphanusa/uatron';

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
</script>

<div
	class="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-4"
	role="dialog"
	aria-modal="true"
	tabindex="-1"
	onclick={(e) => {
		if (e.currentTarget === e.target) onClose();
	}}
	onkeydown={(e) => {
		if (e.key === 'Escape') onClose();
	}}
>
	<div
		class="w-[540px] max-w-full h-[480px] max-h-full rounded-lg border border-[var(--color-border)] bg-[var(--color-surface)] shadow-xl flex flex-col overflow-hidden"
	>
		<header
			class="flex items-center gap-2 border-b border-[var(--color-border)] px-4 py-3 shrink-0"
		>
			<span class="pv-eyebrow">Snippet Palette</span>
			<span class="ml-auto text-[11.5px] font-mono text-[var(--color-faint)]"
				>{snippets.length} snippet</span
			>
			<button class="btn-ghost" onclick={onClose} title="Tutup">×</button>
		</header>

		<div class="flex-1 min-h-0 overflow-auto p-3 space-y-2">
			{#if !snippets.length}
				<p class="text-[13px] text-[var(--color-faint)] text-center pt-8">
					Belum ada snippet. Simpan test lewat tombol <strong>Save snippet</strong> di Form
					editor.
				</p>
			{:else}
				{#each snippets as s (s.id)}
					<div
						class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-2.5 space-y-1"
					>
						<div class="flex items-center gap-2">
							<span class="text-[13px] font-semibold">{s.name}</span>
							<span class="ml-auto text-[10.5px] font-mono text-[var(--color-faint)]"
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
	</div>
</div>
