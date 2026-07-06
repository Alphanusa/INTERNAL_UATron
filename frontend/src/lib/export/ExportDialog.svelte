<script lang="ts">
	import * as Dialog from '$lib/components/ui/dialog/index.js';

	// Modal untuk memilih redact mode saat Export. Parent memutuskan aksi
	// setelahnya (download HTML file). Prop `onClose` fires on any dismiss
	// (X, backdrop, Escape, Cancel) so parent releases its `showExport`
	// flag; Dialog primitive owns the trap-focus + a11y wiring.
	let {
		onClose,
		onExport,
	}: {
		onClose: () => void;
		onExport: (redact: boolean) => void;
	} = $props();

	let open = $state(true);

	function handleOpenChange(v: boolean) {
		if (!v) {
			open = false;
			onClose();
		}
	}
</script>

<Dialog.Root bind:open onOpenChange={handleOpenChange}>
	<Dialog.Content class="p-0 sm:max-w-[440px]">
		<Dialog.Header class="border-b border-[var(--color-border)] px-4 py-3">
			<span class="pv-eyebrow">Export UAT Report</span>
			<Dialog.Title class="sr-only">Export UAT Report</Dialog.Title>
			<Dialog.Description class="sr-only">
				Pilih apakah nilai sensitive di-redact sebelum export.
			</Dialog.Description>
		</Dialog.Header>

		<div class="space-y-3 p-4">
			<p class="text-[13px] text-[var(--color-ink)]">
				Sertakan <strong>redact</strong> untuk nilai global yang ditandai
				<code class="font-mono text-[12px]">sensitive</code>?
			</p>
			<p class="text-[12px] text-[var(--color-dim)]">
				Redact: password &amp; token diganti <code class="font-mono">••••••</code>.
				Nilai non-sensitive tetap ditampilkan apa adanya.
			</p>
		</div>

		<Dialog.Footer
			class="flex items-center gap-2 border-t border-[var(--color-border)] bg-[var(--color-surface-alt)] px-4 py-3"
		>
			<button class="btn-ghost" onclick={() => handleOpenChange(false)}>Batal</button>
			<div class="ml-auto flex items-center gap-2">
				<button class="btn-ghost" onclick={() => onExport(false)}>Tidak, plaintext</button>
				<button class="btn-run" onclick={() => onExport(true)}>Ya, redact</button>
			</div>
		</Dialog.Footer>
	</Dialog.Content>
</Dialog.Root>
