<script lang="ts">
	import type { Config, Input } from '$lib/bindings/github.com/alphanusa/uatron';
	import * as Select from '$lib/components/ui/select/index.js';

	// Right-side inspector for the Run screen. Sensitive keys — declared
	// in config.global or chain.vars with `sensitive: true` — render
	// masked; a per-key 👁 toggle reveals the plaintext locally (no
	// persistence — reload window and it re-masks, plan §11).
	let {
		model,
		selectedChain = $bindable(0),
		vars,
		globals,
		chainParams,
		envName,
	}: {
		model: Config | null;
		selectedChain?: number;
		vars: Record<number, Record<string, unknown>>;
		globals: Record<string, unknown>;
		chainParams: Record<number, Record<string, unknown>>;
		envName: string;
	} = $props();

	let revealed = $state<Record<string, boolean>>({});

	const chainOptions = $derived.by(() => (model?.chains ?? []).map((c, i) => ({ i, name: c.name })));

	function isSensitive(map: Record<string, Input> | undefined, name: string): boolean {
		return !!map?.[name]?.sensitive;
	}

	function display(value: unknown, sensitive: boolean, key: string): string {
		if (sensitive && !revealed[key]) return '••••';
		if (value == null) return '';
		if (typeof value === 'object') return JSON.stringify(value);
		return String(value);
	}

	function toggle(key: string) {
		revealed = { ...revealed, [key]: !revealed[key] };
	}

	const chainVars = $derived(vars?.[selectedChain] ?? {});
	const chainParamValues = $derived(chainParams?.[selectedChain] ?? {});
	const chainDecl = $derived(model?.chains?.[selectedChain]?.vars ?? {});
	const chainParamDecl = $derived(model?.chains?.[selectedChain]?.params ?? {});
</script>

<aside class="h-full overflow-auto border-l border-[var(--color-border)] bg-[var(--color-surface-alt)] p-3 space-y-4">
	<div>
		<p class="pv-label mb-1">Environment</p>
		<p class="text-[12.5px] font-mono">{envName || 'default'}</p>
	</div>

	<div>
		<div class="flex items-center justify-between mb-1">
			<p class="pv-label">Global</p>
			<span class="text-[10px] font-mono text-[var(--color-faint)]"
				>{Object.keys(globals).length}</span
			>
		</div>
		{#if !Object.keys(globals).length}
			<p class="text-[11px] text-[var(--color-faint)]">—</p>
		{:else}
			<ul class="space-y-1">
				{#each Object.entries(globals) as [k, v] (k)}
					{@const sens = isSensitive(model?.config?.global, k)}
					{@const key = 'g:' + k}
					<li class="flex items-baseline gap-1 text-[11.5px] font-mono">
						<span class="text-[var(--color-dim)]">{k}</span>
						<span class="text-[var(--color-faint)]">=</span>
						<span class="truncate flex-1" title={display(v, sens, key)}
							>{display(v, sens, key)}</span
						>
						{#if sens}
							<button
								class="text-[var(--color-faint)] hover:text-[var(--color-brand)]"
								onclick={() => toggle(key)}
								title={revealed[key] ? 'Hide' : 'Reveal'}>👁</button
							>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</div>

	<div>
		<div class="flex items-center gap-2 mb-1">
			<p class="pv-label">Chain vars</p>
			<Select.Root
				type="single"
				value={String(selectedChain)}
				onValueChange={(v) => (selectedChain = Number(v))}
			>
				<Select.Trigger
					size="sm"
					class="h-auto rounded border-[var(--color-border)] bg-[var(--color-surface)] px-1 py-0.5 font-mono text-[11px] text-[var(--color-ink)] focus-visible:ring-[var(--color-brand)]"
				>
					{@const active = chainOptions.find((o) => o.i === selectedChain)}
					{active ? `${active.i + 1} · ${active.name}` : ''}
				</Select.Trigger>
				<Select.Content>
					{#each chainOptions as opt (opt.i)}
						<Select.Item
							value={String(opt.i)}
							label={`${opt.i + 1} · ${opt.name}`}
						>
							{opt.i + 1} · {opt.name}
						</Select.Item>
					{/each}
				</Select.Content>
			</Select.Root>
		</div>
		{#if !Object.keys(chainVars).length}
			<p class="text-[11px] text-[var(--color-faint)]">Belum ada vars.</p>
		{:else}
			<ul class="space-y-1">
				{#each Object.entries(chainVars) as [k, v] (k)}
					{@const sens = isSensitive(chainDecl, k)}
					{@const key = 'cv:' + selectedChain + ':' + k}
					<li class="flex items-baseline gap-1 text-[11.5px] font-mono">
						<span class="text-[var(--color-dim)]">{k}</span>
						<span class="text-[var(--color-faint)]">=</span>
						<span class="truncate flex-1" title={display(v, sens, key)}
							>{display(v, sens, key)}</span
						>
						{#if sens}
							<button
								class="text-[var(--color-faint)] hover:text-[var(--color-brand)]"
								onclick={() => toggle(key)}
								title={revealed[key] ? 'Hide' : 'Reveal'}>👁</button
							>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</div>

	<div>
		<p class="pv-label mb-1">Chain params (overrides)</p>
		{#if !Object.keys(chainParamValues).length}
			<p class="text-[11px] text-[var(--color-faint)]">Pakai default.</p>
		{:else}
			<ul class="space-y-1">
				{#each Object.entries(chainParamValues) as [k, v] (k)}
					{@const sens = isSensitive(chainParamDecl, k)}
					{@const key = 'cp:' + selectedChain + ':' + k}
					<li class="flex items-baseline gap-1 text-[11.5px] font-mono">
						<span class="text-[var(--color-dim)]">{k}</span>
						<span class="text-[var(--color-faint)]">=</span>
						<span class="truncate flex-1" title={display(v, sens, key)}
							>{display(v, sens, key)}</span
						>
						{#if sens}
							<button
								class="text-[var(--color-faint)] hover:text-[var(--color-brand)]"
								onclick={() => toggle(key)}
								title={revealed[key] ? 'Hide' : 'Reveal'}>👁</button
							>
						{/if}
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</aside>
