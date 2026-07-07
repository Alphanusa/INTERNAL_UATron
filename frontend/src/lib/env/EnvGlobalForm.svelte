<script lang="ts">
	import type { Input } from '$lib/bindings/github.com/alphanusa/uatron';
	import { needsInput } from './envDrift';
	import { Checkbox } from '$lib/components/ui/checkbox/index.js';
	import * as Select from '$lib/components/ui/select/index.js';

	// Typed form for one environment's global values. Debounced save
	// (300ms) hits SetEnvGlobal via the parent callback. Sensitive
	// fields render masked with a per-key 👁 reveal (state stays local
	// — no persistence, so a reload re-masks).
	let {
		decl,
		values,
		onChange,
	}: {
		decl: Record<string, Input>;
		values: Record<string, unknown>;
		onChange: (key: string, value: unknown) => void;
	} = $props();

	let revealed = $state<Record<string, boolean>>({});
	let timers = $state<Record<string, number>>({});
	let dirty = $state<Record<string, unknown>>({});

	const names = $derived(Object.keys(decl ?? {}));

	function currentValue(name: string): unknown {
		if (name in dirty) return dirty[name];
		if (name in values) return values[name];
		return decl[name]?.default;
	}

	function schedule(name: string, value: unknown) {
		dirty = { ...dirty, [name]: value };
		const prev = timers[name];
		if (prev !== undefined) clearTimeout(prev);
		timers = {
			...timers,
			[name]: setTimeout(() => {
				onChange(name, value);
				timers = Object.fromEntries(
					Object.entries(timers).filter(([k]) => k !== name),
				);
				// NOTE: dirty[name] is intentionally NOT cleared here.
				// The $effect below drops the entry only when `values`
				// (from the parent) catches up. Clearing synchronously
				// races with the backend round-trip and snaps the input
				// back to the stale value mid-keystroke.
			}, 300) as unknown as number,
		};
	}

	// Reactive dirty clear: drop an entry the moment the parent's
	// `values` prop reflects what we last sent. Guards against the
	// revert-and-jump flicker while the SetEnvGlobal round-trip is in
	// flight — combined with the parent's optimistic session update,
	// `values` catches up on the same tick as the schedule callback
	// fires, so dirty stays clean and the input never blinks.
	$effect(() => {
		const keys = Object.keys(dirty);
		if (!keys.length) return;
		let changed = false;
		const next: Record<string, unknown> = {};
		for (const k of keys) {
			if (k in values && Object.is(values[k], dirty[k])) {
				changed = true;
				continue;
			}
			next[k] = dirty[k];
		}
		if (changed) dirty = next;
	});

	function inputType(t: string, revealedFlag: boolean): string {
		if (t === 'password') return revealedFlag ? 'text' : 'password';
		if (t === 'number') return 'number';
		return 'text';
	}
</script>

{#if names.length}
	<div class="space-y-3">
		{#each names as name (name)}
			{@const in_ = decl[name]}
			{@const sens = !!in_.sensitive}
			{@const reveal = !!revealed[name]}
			<div class="space-y-1">
				<div class="flex items-center gap-2">
					<label for="eg-{name}" class="text-[11.5px] font-mono text-[var(--color-dim)]"
						>{name}
						{#if in_.required}<span class="text-[var(--color-fail)]">*</span>{/if}</label
					>
					{#if sens}
						<span class="pill-idle">sensitive</span>
					{/if}
					{#if needsInput(in_, currentValue(name))}
						<span
							class="rounded bg-[var(--color-fail-bg)] text-[var(--color-fail)] text-[10px] font-mono px-1.5 py-0.5"
							title="Belum diisi — dibutuhkan untuk run"
						>
							belum diisi
						</span>
					{/if}
					{#if in_.description}
						<span class="text-[10.5px] text-[var(--color-faint)]">{in_.description}</span>
					{/if}
				</div>
				<div class="flex items-center gap-1">
					{#if in_.type === 'boolean'}
						<Checkbox
							id="eg-{name}"
							checked={Boolean(currentValue(name))}
							onCheckedChange={(v) => schedule(name, Boolean(v))}
						/>
					{:else if in_.type === 'select'}
						<Select.Root
							type="single"
							value={String(currentValue(name) ?? '')}
							onValueChange={(v) => schedule(name, v)}
						>
							<Select.Trigger
								id="eg-{name}"
								size="sm"
								class="h-auto w-full flex-1 rounded border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 font-mono text-[12.5px] text-[var(--color-ink)] focus-visible:ring-[var(--color-brand)]"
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
							id="eg-{name}"
							type="number"
							class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-brand)]"
							value={Number(currentValue(name) ?? 0)}
							oninput={(e) => {
								const v = (e.currentTarget as HTMLInputElement).valueAsNumber;
								schedule(name, Number.isNaN(v) ? 0 : v);
							}}
						/>
					{:else}
						<input
							id="eg-{name}"
							type={inputType(in_.type, reveal)}
							class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-brand)]"
							value={String(currentValue(name) ?? '')}
							oninput={(e) =>
								schedule(name, (e.currentTarget as HTMLInputElement).value)}
						/>
					{/if}
					{#if sens}
						<button
							class="btn-ghost"
							onclick={() => (revealed = { ...revealed, [name]: !reveal })}
							title={reveal ? 'Sembunyikan' : 'Tampilkan'}>👁</button
						>
					{/if}
				</div>
			</div>
		{/each}
	</div>
{:else}
	<p class="text-[12px] text-[var(--color-faint)]">
		Belum ada key global yang dideklarasikan di <code class="font-mono">uat.yml</code>.
	</p>
{/if}
