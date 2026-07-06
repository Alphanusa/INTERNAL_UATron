<script lang="ts">
	import type { RecentFile } from '$lib/bindings/github.com/alphanusa/uatron';

	// Full-screen welcome when no document is loaded. Offers two entry
	// points that also set the initial mode per plan §14:
	//   - New project  → mode "build" (editor lands Step 11).
	//   - Open project → mode "run".
	// Recent files below are all Open-style.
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

	let newPath = $state<string>('');
	let openPath = $state<string>('');
	let error = $state<string>('');

	function basename(p: string): string {
		const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
		return i >= 0 ? p.slice(i + 1) : p;
	}
	function dirname(p: string): string {
		const i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
		return i >= 0 ? p.slice(0, i) : '';
	}

	function submitNew() {
		error = '';
		const p = newPath.trim();
		if (!p) {
			error = 'Path project baru diperlukan';
			return;
		}
		onNew(p);
	}
	function submitOpen() {
		error = '';
		const p = openPath.trim();
		if (!p) {
			error = 'Path uat.yml yang mau dibuka diperlukan';
			return;
		}
		onOpen(p);
	}
</script>

<div class="fixed inset-0 z-50 flex items-center justify-center bg-[var(--color-surface)] p-6">
	<div class="w-[720px] max-w-full space-y-6">
		<header class="space-y-2">
			<p class="pv-eyebrow">UATron</p>
			<h1 class="pv-title">UAT orchestration untuk tester manusia</h1>
			<p class="text-[13px] text-[var(--color-dim)]">
				Rangkai skenario command + http dalam satu chain, jalankan, dan berikan
				verdict Pass / Failed / Skip sendiri.
			</p>
		</header>

		<div class="grid grid-cols-2 gap-4">
			<section
				class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-4 space-y-3"
			>
				<p
					class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
				>
					New project
				</p>
				<p class="text-[12px] text-[var(--color-dim)]">
					Bikin <code class="font-mono">uat.yml</code> baru dari template minimal.
				</p>
				<input
					type="text"
					placeholder="mis. /home/tester/proj/uat.yml"
					class="w-full rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					bind:value={newPath}
					onkeydown={(e) => {
						if (e.key === 'Enter') submitNew();
					}}
				/>
				<button class="btn-run w-full justify-center" onclick={submitNew}>+ New</button>
			</section>

			<section
				class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-4 space-y-3"
			>
				<p
					class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
				>
					Open project
				</p>
				<p class="text-[12px] text-[var(--color-dim)]">
					Buka <code class="font-mono">uat.yml</code> yang sudah ada.
				</p>
				<input
					type="text"
					placeholder="mis. docs/uat.yml"
					class="w-full rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					bind:value={openPath}
					onkeydown={(e) => {
						if (e.key === 'Enter') submitOpen();
					}}
				/>
				<button class="btn-ghost w-full justify-center" onclick={submitOpen}
					>⬆ Open</button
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
