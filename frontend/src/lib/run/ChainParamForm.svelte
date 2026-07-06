<script lang="ts">
	import type { Input } from '$lib/bindings/github.com/alphanusa/uatron';
	import { Checkbox } from '$lib/components/ui/checkbox/index.js';
	import * as Select from '$lib/components/ui/select/index.js';

	// Renders one form control per chain-scope param. The parent owns
	// the value map; we call setValue(name, value) on every input event so
	// the AppService keeps the engine's overrides in sync.
	let {
		params,
		values,
		setValue,
	}: {
		params: Record<string, Input>;
		values: Record<string, unknown>;
		setValue: (name: string, value: unknown) => void;
	} = $props();

	const names = $derived(Object.keys(params ?? {}));

	function currentValue(name: string): unknown {
		if (name in values) return values[name];
		return params[name]?.default;
	}

	function inputType(t: string): string {
		if (t === 'password') return 'password';
		if (t === 'number') return 'number';
		return 'text';
	}
</script>

{#if names.length}
	<div
		class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface-alt)] p-2.5 space-y-2"
	>
		<p class="pv-label">Chain params</p>
		<div class="grid grid-cols-[minmax(120px,180px)_1fr] gap-x-3 gap-y-2 items-center">
			{#each names as name (name)}
				{@const in_ = params[name]}
				<label class="text-[12px] font-mono text-[var(--color-dim)]" for="cp-{name}">
					{name}
					{#if in_.required}
						<span class="text-[var(--color-fail)]">*</span>
					{/if}
				</label>
				{#if in_.type === 'boolean'}
					<Checkbox
						id="cp-{name}"
						checked={Boolean(currentValue(name))}
						onCheckedChange={(v) => setValue(name, Boolean(v))}
					/>
				{:else if in_.type === 'select'}
					<Select.Root
						type="single"
						value={String(currentValue(name) ?? '')}
						onValueChange={(v) => setValue(name, v)}
					>
						<Select.Trigger
							id="cp-{name}"
							size="sm"
							class="h-auto w-full rounded border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 font-mono text-[12.5px] text-[var(--color-ink)] focus-visible:ring-[var(--color-brand)]"
						>
							{String(currentValue(name) ?? '')}
						</Select.Trigger>
						<Select.Content>
							{#each in_.options ?? [] as opt (opt)}
								<Select.Item value={opt} label={opt}>{opt}</Select.Item>
							{/each}
						</Select.Content>
					</Select.Root>
				{:else if in_.type === 'number'}
					<input
						id="cp-{name}"
						type="number"
						class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-brand)]"
						value={Number(currentValue(name) ?? 0)}
						oninput={(e) => {
							const v = (e.currentTarget as HTMLInputElement).valueAsNumber;
							setValue(name, Number.isNaN(v) ? 0 : v);
						}}
					/>
				{:else}
					<input
						id="cp-{name}"
						type={inputType(in_.type)}
						class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-brand)]"
						value={String(currentValue(name) ?? '')}
						oninput={(e) => setValue(name, (e.currentTarget as HTMLInputElement).value)}
					/>
				{/if}
			{/each}
		</div>
	</div>
{/if}
