<script lang="ts">
	// Modal untuk memilih redact mode saat Export. Parent memutuskan aksi
	// setelahnya (download HTML file).
	let {
		onClose,
		onExport,
	}: {
		onClose: () => void;
		onExport: (redact: boolean) => void;
	} = $props();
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
		class="w-[440px] max-w-full rounded-lg border border-[var(--color-border)] bg-[var(--color-surface)] shadow-xl overflow-hidden"
	>
		<header
			class="flex items-center gap-2 border-b border-[var(--color-border)] px-4 py-3"
		>
			<span class="pv-eyebrow">Export UAT Report</span>
			<button class="btn-ghost ml-auto" onclick={onClose} title="Tutup">×</button>
		</header>

		<div class="p-4 space-y-3">
			<p class="text-[13px] text-[var(--color-ink)]">
				Sertakan <strong>redact</strong> untuk nilai global yang ditandai
				<code class="text-[12px] font-mono">sensitive</code>?
			</p>
			<p class="text-[12px] text-[var(--color-dim)]">
				Redact: password &amp; token diganti <code class="font-mono">••••••</code>.
				Nilai non-sensitive tetap ditampilkan apa adanya.
			</p>
		</div>

		<footer
			class="flex items-center gap-2 border-t border-[var(--color-border)] bg-[var(--color-surface-alt)] px-4 py-3"
		>
			<button class="btn-ghost" onclick={onClose}>Batal</button>
			<div class="ml-auto flex items-center gap-2">
				<button class="btn-ghost" onclick={() => onExport(false)}>
					Tidak, plaintext
				</button>
				<button class="btn-run" onclick={() => onExport(true)}>
					Ya, redact
				</button>
			</div>
		</footer>
	</div>
</div>
