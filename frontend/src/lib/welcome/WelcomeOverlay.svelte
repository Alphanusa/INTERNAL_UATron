<script lang="ts">
	import {
		AppService,
		type RecentFile,
	} from '$lib/bindings/github.com/alphanusa/uatron';

	// Full-screen welcome when no document is loaded. Two entry points
	// per plan §14 — New (starts Build mode) and Open (starts Run
	// mode). Both use native OS pickers so the tester never has to type
	// or paste a path.
	let {
		recent,
		onNew,
		onOpen,
		onForget,
	}: {
		recent: RecentFile[];
		onNew: (path: string) => void;
		onOpen: (path: string) => void;
		onForget: (path: string) => void;
	} = $props();

	let error = $state<string>('');
	let busy = $state<boolean>(false);

	function basename(p: string): string {
		const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
		return i >= 0 ? p.slice(i + 1) : p;
	}
	function dirname(p: string): string {
		const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
		return i >= 0 ? p.slice(0, i) : '';
	}

	async function browseOpen() {
		error = '';
		busy = true;
		try {
			const p = await AppService.OpenFileDialog();
			if (p) onOpen(p);
		} catch (e) {
			error = String(e);
		} finally {
			busy = false;
		}
	}

	async function browseNew() {
		error = '';
		busy = true;
		try {
			const p = await AppService.SaveFileDialogAs();
			if (p) onNew(p);
		} catch (e) {
			error = String(e);
		} finally {
			busy = false;
		}
	}
</script>

<div class="fixed inset-0 z-50 flex items-center justify-center bg-[var(--color-surface)] p-6">
	<div class="w-[720px] max-w-full space-y-6">
		<header class="space-y-2">
			<p class="pv-eyebrow">UATron</p>
			<h1 class="pv-title">UAT orchestration untuk tester manusia</h1>
			<p class="text-[13px] text-[var(--color-dim)]">
				Rangkai skenario command + http dalam satu chain, jalankan, dan berikan verdict
				Pass / Failed / Skip sendiri.
			</p>
		</header>

		<div class="grid grid-cols-2 gap-4">
			<section
				class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-5 space-y-3"
			>
				<p
					class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
				>
					New project
				</p>
				<p class="text-[12px] text-[var(--color-dim)]">
					Bikin <code class="font-mono">uat.yml</code> baru dari template minimal — pilih
					lokasinya lewat file browser.
				</p>
				<button
					class="btn-run w-full justify-center"
					onclick={browseNew}
					disabled={busy}
				>
					+ New project…
				</button>
			</section>

			<section
				class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-5 space-y-3"
			>
				<p
					class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
				>
					Open project
				</p>
				<p class="text-[12px] text-[var(--color-dim)]">
					Buka <code class="font-mono">uat.yml</code> yang sudah ada dari komputermu.
				</p>
				<button
					class="btn-ghost w-full justify-center"
					onclick={browseOpen}
					disabled={busy}>⬆ Open project…</button
				>
			</section>
		</div>

		{#if error}
			<p class="text-[12px] text-[var(--color-fail)]">{error}</p>
		{/if}

		{#if recent.length}
			<section class="space-y-2">
				<p
					class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
				>
					Recent
				</p>
				<ul class="space-y-1">
					{#each recent as r (r.path)}
						<li
							class="flex items-center gap-2 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2.5 py-1.5 text-[12.5px]"
						>
							<button
								class="flex-1 text-left truncate hover:text-[var(--color-accent)]"
								onclick={() => onOpen(r.path)}
								title={r.path}
							>
								<span class="font-mono">{basename(r.path)}</span>
								<span
									class="ml-2 font-mono text-[10.5px] text-[var(--color-faint)]"
									>{dirname(r.path)}</span
								>
							</button>
							<button
								class="text-[var(--color-faint)] hover:text-[var(--color-fail)]"
								onclick={() => onForget(r.path)}
								title="Hapus dari recent">×</button
							>
						</li>
					{/each}
				</ul>
			</section>
		{/if}
	</div>
</div>
