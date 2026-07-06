<script lang="ts">
	import type { EnvView, Input } from '$lib/bindings/github.com/alphanusa/uatron';
	import { envDriftCount } from './envDrift';

	// Compact env picker for the topbar. Click to open the menu; picking
	// an item activates that env; "Manage envs…" opens the full manager
	// modal. Parent owns the loading/refresh cycle.
	let {
		envs,
		activeId,
		decl,
		onActivate,
		onManage,
	}: {
		envs: EnvView[];
		activeId: string;
		decl: Record<string, Input>;
		onActivate: (id: string) => void;
		onManage: () => void;
	} = $props();

	let open = $state<boolean>(false);
	let host: HTMLDivElement | null = $state(null);

	const activeName = $derived.by(() => envs.find((e) => e.id === activeId)?.name ?? 'default');
	const activeEnv = $derived.by(() => envs.find((e) => e.id === activeId));
	const activeDrift = $derived.by(() =>
		activeEnv ? envDriftCount(decl ?? {}, activeEnv) : 0,
	);

	function onDocClick(ev: MouseEvent) {
		if (!open || !host) return;
		if (!host.contains(ev.target as Node)) open = false;
	}

	$effect(() => {
		if (open) {
			document.addEventListener('mousedown', onDocClick);
			return () => document.removeEventListener('mousedown', onDocClick);
		}
	});
</script>

<div class="relative" bind:this={host}>
	<button
		class="inline-flex items-center gap-1.5 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[11.5px] font-mono hover:bg-[var(--color-surface-alt)]"
		onclick={() => (open = !open)}
		title="Environment aktif"
	>
		<span class="text-[var(--color-dim)]">env:</span>
		<span class="text-[var(--color-ink)]">{activeName}</span>
		{#if activeDrift > 0}
			<span
				class="h-1.5 w-1.5 rounded-full bg-[var(--color-run)]"
				title="{activeDrift} global belum diisi di environment aktif"
			></span>
		{/if}
		<span class="text-[var(--color-faint)]">▾</span>
	</button>
	{#if open}
		<div
			class="absolute right-0 z-40 mt-1 w-52 rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] shadow-lg"
		>
			<ul class="py-1">
				{#each envs as e (e.id)}
					{@const d = envDriftCount(decl ?? {}, e)}
					<li>
						<button
							class="flex w-full items-center gap-2 px-3 py-1.5 text-left text-[12px] font-mono hover:bg-[var(--color-surface-alt)]"
							onclick={() => {
								onActivate(e.id);
								open = false;
							}}
						>
							<span
								class="h-1.5 w-1.5 rounded-full {e.id === activeId
									? 'bg-[var(--color-accent)]'
									: 'bg-transparent border border-[var(--color-border)]'}"
							></span>
							<span>{e.name}</span>
							{#if d > 0}
								<span
									class="ml-auto h-1.5 w-1.5 rounded-full bg-[var(--color-run)]"
									title="{d} global belum diisi"
								></span>
							{/if}
						</button>
					</li>
				{/each}
			</ul>
			<div class="border-t border-[var(--color-border)]"></div>
			<button
				class="flex w-full items-center gap-1 px-3 py-1.5 text-left text-[11.5px] font-mono text-[var(--color-accent)] hover:bg-[var(--color-surface-alt)]"
				onclick={() => {
					onManage();
					open = false;
				}}
			>
				Manage envs…
			</button>
		</div>
	{/if}
</div>
