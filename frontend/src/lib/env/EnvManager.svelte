<script lang="ts">
	import type { EnvView, Input } from '$lib/bindings/github.com/alphanusa/uatron';
	import EnvGlobalForm from './EnvGlobalForm.svelte';
	import { envDriftCount } from './envDrift';
	import * as Dialog from '$lib/components/ui/dialog/index.js';

	// Modal for managing environments. Parent supplies the list and
	// active id; every mutation goes through a callback so the parent
	// can talk to the AppService.
	let {
		envs,
		activeId,
		decl,
		onClose,
		onActivate,
		onCreate,
		onRename,
		onDelete,
		onSetGlobal,
	}: {
		envs: EnvView[];
		activeId: string;
		decl: Record<string, Input>;
		onClose: () => void;
		onActivate: (id: string) => void;
		onCreate: (name: string) => Promise<void>;
		onRename: (id: string, name: string) => Promise<void>;
		onDelete: (id: string) => Promise<void>;
		onSetGlobal: (id: string, key: string, value: unknown) => void;
	} = $props();

	// Local selection tracks which env the RHS displays. Seeds from
	// active on mount / whenever active flips to an id we haven't
	// selected before; if the user picks another it stays there until
	// the modal closes.
	let selectedId = $state<string>('');
	$effect(() => {
		if (selectedId === '' || !envs.find((e) => e.id === selectedId)) {
			selectedId = activeId || envs[0]?.id || '';
		}
	});

	const selected = $derived(envs.find((e) => e.id === selectedId));

	let newName = $state<string>('');
	let renameDraft = $state<string>('');
	let renameError = $state<string>('');
	let createError = $state<string>('');

	$effect(() => {
		renameDraft = selected?.name ?? '';
		renameError = '';
	});

	async function submitCreate() {
		createError = '';
		const name = newName.trim();
		if (!name) return;
		try {
			await onCreate(name);
			newName = '';
		} catch (e) {
			createError = String(e);
		}
	}

	async function submitRename() {
		if (!selected) return;
		if (renameDraft.trim() === selected.name) return;
		renameError = '';
		try {
			await onRename(selected.id, renameDraft.trim());
		} catch (e) {
			renameError = String(e);
		}
	}

	async function submitDelete() {
		if (!selected) return;
		if (!confirm(`Hapus environment "${selected.name}"?`)) return;
		try {
			await onDelete(selected.id);
		} catch (e) {
			alert(String(e));
		}
	}

	let open = $state(true);

	function handleOpenChange(v: boolean) {
		if (!v) {
			open = false;
			onClose();
		}
	}
</script>

<Dialog.Root bind:open onOpenChange={handleOpenChange}>
	<Dialog.Content
		class="flex h-[520px] max-h-full w-[720px] max-w-full flex-col overflow-hidden p-0 sm:max-w-[720px]"
		showCloseButton={false}
	>
		<Dialog.Header
			class="flex flex-row items-center gap-2 border-b border-[var(--color-border)] px-4 py-3"
		>
			<span class="pv-eyebrow">Environments</span>
			<Dialog.Title class="sr-only">Environments</Dialog.Title>
			<Dialog.Description class="sr-only">Kelola daftar environment.</Dialog.Description>
			<span class="ml-auto font-mono text-[11.5px] text-[var(--color-faint)]"
				>{envs.length} env</span
			>
			<button class="btn-ghost" onclick={() => handleOpenChange(false)} title="Tutup">×</button>
		</Dialog.Header>

		<div class="grid min-h-0 flex-1 grid-cols-[200px_1fr]">
			<!-- List sidebar -->
			<aside
				class="border-r border-[var(--color-border)] bg-[var(--color-surface-alt)] p-2 overflow-auto space-y-1"
			>
				{#each envs as e (e.id)}
					{@const d = envDriftCount(decl ?? {}, e)}
					<button
						class="flex w-full items-center gap-2 rounded px-2 py-1 text-left text-[12.5px] font-mono {e.id ===
						selectedId
							? 'bg-[var(--color-surface)] border border-[var(--color-border)]'
							: 'hover:bg-[var(--color-surface)]'}"
						onclick={() => (selectedId = e.id)}
					>
						<span
							class="h-1.5 w-1.5 rounded-full {e.id === activeId
								? 'bg-[var(--color-brand)]'
								: 'bg-transparent border border-[var(--color-border)]'}"
							title={e.id === activeId ? 'Aktif' : ''}
						></span>
						<span class="truncate">{e.name}</span>
						{#if d > 0}
							<span
								class="ml-auto h-1.5 w-1.5 rounded-full bg-[var(--color-run)]"
								title="{d} global belum diisi"
							></span>
						{/if}
					</button>
				{/each}
				<div class="border-t border-[var(--color-border)] pt-2 mt-2 space-y-1">
					<input
						type="text"
						placeholder="Nama env baru"
						bind:value={newName}
						class="w-full rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-brand)]"
						onkeydown={(e) => {
							if (e.key === 'Enter') void submitCreate();
						}}
					/>
					<button class="btn-ghost w-full justify-center" onclick={submitCreate}
						>+ Buat</button
					>
					{#if createError}
						<p class="text-[10.5px] text-[var(--color-fail)]">{createError}</p>
					{/if}
				</div>
			</aside>

			<!-- Detail -->
			<section class="p-4 overflow-auto space-y-4">
				{#if selected}
					<div class="space-y-1">
						<label
							for="rename-input"
							class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
							>Nama</label
						>
						<div class="flex items-center gap-2">
							<input
								id="rename-input"
								type="text"
								class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[13px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-brand)]"
								bind:value={renameDraft}
								onblur={submitRename}
								onkeydown={(e) => {
									if (e.key === 'Enter') submitRename();
								}}
							/>
							{#if selected.id === activeId}
								<span class="chip-pass">aktif</span>
							{:else}
								<button class="btn-run" onclick={() => onActivate(selected.id)}
									>Aktifkan</button
								>
							{/if}
						</div>
						{#if renameError}
							<p class="text-[10.5px] text-[var(--color-fail)]">{renameError}</p>
						{/if}
					</div>

					<div class="space-y-2">
						<p
							class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
						>
							Global values
						</p>
						<EnvGlobalForm
							{decl}
							values={selected.global}
							onChange={(k, v) => onSetGlobal(selected.id, k, v)}
						/>
					</div>

					<div class="pt-2 border-t border-[var(--color-border)]">
						<button class="btn-ghost" onclick={submitDelete} title="Hapus env"
							>Hapus environment</button
						>
					</div>
				{:else}
					<p class="text-[12px] text-[var(--color-faint)]">Pilih env di sisi kiri.</p>
				{/if}
			</section>
		</div>
	</Dialog.Content>
</Dialog.Root>
