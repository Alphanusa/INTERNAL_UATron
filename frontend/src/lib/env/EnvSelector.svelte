<script lang="ts">
	import type { EnvView, Input } from '$lib/bindings/github.com/alphanusa/uatron';
	import { envDriftCount } from './envDrift';
	import * as DropdownMenu from '$lib/components/ui/dropdown-menu/index.js';

	// Compact env picker for the topbar. Click to open the menu; picking
	// an item activates that env; "Manage envs…" opens the full manager
	// modal. DropdownMenu (bits-ui) owns the outside-click / Escape /
	// keyboard-nav wiring — parent still owns loading/refresh.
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

	const activeName = $derived.by(() => envs.find((e) => e.id === activeId)?.name ?? 'default');
	const activeEnv = $derived.by(() => envs.find((e) => e.id === activeId));
	const activeDrift = $derived.by(() =>
		activeEnv ? envDriftCount(decl ?? {}, activeEnv) : 0,
	);
</script>

<DropdownMenu.Root>
	<DropdownMenu.Trigger
		class="inline-flex items-center gap-1.5 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 font-mono text-[11.5px] hover:bg-[var(--color-surface-alt)] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[var(--color-brand)]"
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
	</DropdownMenu.Trigger>
	<DropdownMenu.Content align="end" class="w-52">
		<DropdownMenu.Group>
			{#each envs as e (e.id)}
				{@const d = envDriftCount(decl ?? {}, e)}
				<DropdownMenu.Item
					class="font-mono text-[12px]"
					onSelect={() => onActivate(e.id)}
				>
					<span
						class="h-1.5 w-1.5 rounded-full {e.id === activeId
							? 'bg-[var(--color-brand)]'
							: 'border border-[var(--color-border)] bg-transparent'}"
					></span>
					<span>{e.name}</span>
					{#if d > 0}
						<span
							class="ml-auto h-1.5 w-1.5 rounded-full bg-[var(--color-run)]"
							title="{d} global belum diisi"
						></span>
					{/if}
				</DropdownMenu.Item>
			{/each}
		</DropdownMenu.Group>
		<DropdownMenu.Separator />
		<DropdownMenu.Item
			class="font-mono text-[11.5px] text-[var(--color-brand)]"
			onSelect={() => onManage()}
		>
			Manage envs…
		</DropdownMenu.Item>
	</DropdownMenu.Content>
</DropdownMenu.Root>
