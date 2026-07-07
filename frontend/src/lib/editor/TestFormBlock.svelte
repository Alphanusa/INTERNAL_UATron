<script lang="ts">
	import type { Test } from '$lib/bindings/github.com/alphanusa/uatron';
	import {
		HTTP_HEADER_NAMES,
		headerValuesFor,
		COMMON_ENV_KEYS,
	} from './comboboxSuggestions';
	import * as Select from '$lib/components/ui/select/index.js';

	// Single-test editor block — used inside the FormEditor's long
	// scroll. Owns its own dirty/debounce state so multiple test blocks
	// on screen don't stomp each other's in-flight edits. Callbacks
	// funnel back up to +page.svelte → PatchTestField / DeleteTest /
	// PatchTestMode / SaveTestAsSnippet.
	let {
		test,
		ci,
		ti,
		collapseNonce = 0,
		expandNonce = 0,
		onPatch,
		onModeSwitch,
		onDelete,
		onSaveSnippet,
	}: {
		test: Test;
		ci: number;
		ti: number;
		// Nonces bumped by FormEditor's Collapse All / Expand All buttons.
		// $effect below watches them so a click closes / opens every test.
		collapseNonce?: number;
		expandNonce?: number;
		onPatch: (ci: number, ti: number, subPath: string, value: unknown) => Promise<void>;
		onModeSwitch: (ci: number, ti: number, newMode: string) => Promise<void>;
		onDelete: (ci: number, ti: number) => Promise<void>;
		onSaveSnippet: (ci: number, ti: number) => Promise<void>;
	} = $props();

	let timers = $state<Record<string, number>>({});
	let dirty = $state<Record<string, unknown>>({});
	let collapsed = $state<boolean>(false);

	// Broadcast collapse / expand from the FormEditor toolbar.
	$effect(() => {
		if (collapseNonce > 0) collapsed = true;
	});
	$effect(() => {
		if (expandNonce > 0) collapsed = false;
	});

	function currentValue(subPath: string, fallback: unknown): unknown {
		if (subPath in dirty) return dirty[subPath];
		const parts = subPath.split('.');
		let node: unknown = test;
		for (const p of parts) {
			if (node == null || typeof node !== 'object') return fallback;
			node = (node as Record<string, unknown>)[p];
		}
		return node ?? fallback;
	}

	// Drop dirty entries once the reactive `test` prop reflects them.
	$effect(() => {
		const keys = Object.keys(dirty);
		if (!keys.length) return;
		let changed = false;
		const next: Record<string, unknown> = {};
		for (const k of keys) {
			const parts = k.split('.');
			let node: unknown = test;
			for (const p of parts) {
				if (node == null || typeof node !== 'object') {
					node = undefined;
					break;
				}
				node = (node as Record<string, unknown>)[p];
			}
			if (node === undefined && dirty[k] === '') {
				changed = true;
				continue;
			}
			if (JSON.stringify(node) === JSON.stringify(dirty[k])) {
				changed = true;
				continue;
			}
			next[k] = dirty[k];
		}
		if (changed) dirty = next;
	});

	function schedule(subPath: string, value: unknown, delay = 300) {
		dirty = { ...dirty, [subPath]: value };
		const prev = timers[subPath];
		if (prev !== undefined) clearTimeout(prev);
		timers = {
			...timers,
			[subPath]: setTimeout(() => {
				void onPatch(ci, ti, subPath, value);
				timers = Object.fromEntries(
					Object.entries(timers).filter(([k]) => k !== subPath),
				);
			}, delay) as unknown as number,
		};
	}
	function pushNow(subPath: string, value: unknown) {
		if (timers[subPath] !== undefined) clearTimeout(timers[subPath]);
		timers = Object.fromEntries(Object.entries(timers).filter(([k]) => k !== subPath));
		dirty = { ...dirty, [subPath]: value };
		void onPatch(ci, ti, subPath, value);
	}

	async function handleDelete() {
		if (!window.confirm(`Hapus test "${test.id}"?`)) return;
		await onDelete(ci, ti);
	}

	// --- Headers helpers ---
	function currentHeaders(): Record<string, string> {
		return (currentValue('http.headers', {}) as Record<string, string>) ?? {};
	}
	function setHeader(k: string, v: string) {
		schedule('http.headers', { ...currentHeaders(), [k]: v });
	}
	function renameHeader(oldKey: string, newKey: string) {
		if (oldKey === newKey || !newKey) return;
		const cur = { ...currentHeaders() };
		const val = cur[oldKey];
		delete cur[oldKey];
		cur[newKey] = val;
		pushNow('http.headers', cur);
	}
	function addHeader() {
		const cur = currentHeaders();
		let key = 'X-Header';
		let n = 1;
		while (key in cur) key = `X-Header-${n++}`;
		pushNow('http.headers', { ...cur, [key]: '' });
	}
	function removeHeader(k: string) {
		const cur = { ...currentHeaders() };
		delete cur[k];
		pushNow('http.headers', cur);
	}

	// --- Args helpers ---
	function currentArgs(): string[] {
		return (currentValue('command.args', []) as string[]) ?? [];
	}
	function setArg(i: number, v: string) {
		const arr = [...currentArgs()];
		arr[i] = v;
		schedule('command.args', arr);
	}
	function addArg() {
		pushNow('command.args', [...currentArgs(), '']);
	}
	function removeArg(i: number) {
		pushNow('command.args', currentArgs().filter((_, idx) => idx !== i));
	}

	// --- Env helpers ---
	function currentEnv(): Record<string, string> {
		return (currentValue('command.env', {}) as Record<string, string>) ?? {};
	}
	function setEnvVal(k: string, v: string) {
		schedule('command.env', { ...currentEnv(), [k]: v });
	}
	function renameEnvKey(oldK: string, newK: string) {
		if (oldK === newK || !newK) return;
		const cur = { ...currentEnv() };
		const val = cur[oldK];
		delete cur[oldK];
		cur[newK] = val;
		pushNow('command.env', cur);
	}
	function addEnvKey() {
		const cur = currentEnv();
		let key = 'ENV_VAR';
		let n = 1;
		while (key in cur) key = `ENV_VAR_${n++}`;
		pushNow('command.env', { ...cur, [key]: '' });
	}
	function removeEnvKey(k: string) {
		const cur = { ...currentEnv() };
		delete cur[k];
		pushNow('command.env', cur);
	}

	// --- Params ---
	type ParamRow = { name: string; type: string; default: string; description: string };
	const PARAM_TYPES = ['text', 'password', 'number', 'boolean', 'select'];
	function currentParams(): Record<string, unknown> {
		return (currentValue('params', {}) as Record<string, unknown>) ?? {};
	}
	function paramRows(): ParamRow[] {
		const p = currentParams();
		return Object.entries(p).map(([name, decl]) => {
			const d = (decl ?? {}) as Record<string, unknown>;
			return {
				name,
				type: (d.type as string) ?? 'text',
				default: String(d.default ?? ''),
				description: (d.description as string) ?? '',
			};
		});
	}
	function setParamField(name: string, field: keyof ParamRow, value: string) {
		const cur = { ...currentParams() };
		const decl = { ...((cur[name] ?? {}) as Record<string, unknown>) };
		decl[field] = value;
		cur[name] = decl;
		schedule('params', cur);
	}
	function renameParam(oldName: string, newName: string) {
		if (oldName === newName || !newName) return;
		const cur = { ...currentParams() };
		const decl = cur[oldName];
		delete cur[oldName];
		cur[newName] = decl;
		pushNow('params', cur);
	}
	function addParam() {
		const cur = currentParams();
		let key = 'param';
		let n = 1;
		while (key in cur) key = `param_${n++}`;
		pushNow('params', { ...cur, [key]: { type: 'text', default: '' } });
	}
	function removeParam(name: string) {
		const cur = { ...currentParams() };
		delete cur[name];
		pushNow('params', cur);
	}

	function bodyAsJSON(): string {
		const v = currentValue('http.body', undefined);
		if (v === undefined || v === null) return '';
		try {
			return JSON.stringify(v, null, 2);
		} catch {
			return String(v);
		}
	}
	function commitBody(raw: string) {
		if (raw.trim() === '') {
			schedule('http.body', null);
			return;
		}
		try {
			schedule('http.body', JSON.parse(raw));
		} catch {
			schedule('http.body', raw);
		}
	}

	function listRows(subPath: 'preconditions' | 'steps'): string[] {
		return (currentValue(subPath, []) as string[]) ?? [];
	}
	function setListItem(subPath: 'preconditions' | 'steps', i: number, val: string) {
		const arr = [...listRows(subPath)];
		arr[i] = val;
		schedule(subPath, arr);
	}
	function addListItem(subPath: 'preconditions' | 'steps') {
		pushNow(subPath, [...listRows(subPath), '']);
	}
	function removeListItem(subPath: 'preconditions' | 'steps', i: number) {
		pushNow(subPath, listRows(subPath).filter((_, idx) => idx !== i));
	}

	const HTTP_METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS'];
	const modePillClass = $derived(
		String(currentValue('mode', 'http')) === 'http' ? 'pill-http' : 'pill-cmd',
	);
</script>

<article class="fe-test">
	<header class="fe-test-head">
		<span class="font-mono text-[12px] font-semibold text-[var(--color-ink)]">{test.id}</span>
		<span class={modePillClass}>{test.mode || '?'}</span>
		<input
			type="text"
			class="fe-input flex-1 min-w-[160px]"
			value={String(currentValue('name', ''))}
			placeholder="Nama test"
			oninput={(e) => schedule('name', (e.currentTarget as HTMLInputElement).value)}
		/>
		<div class="ml-auto flex items-center gap-1">
			<button
				class="btn-mini"
				onclick={() => (collapsed = !collapsed)}
				title={collapsed ? 'Buka detail' : 'Tutup detail'}
			>
				{collapsed ? '▸' : '▾'}
			</button>
			<button
				class="btn-mini"
				onclick={() => void onSaveSnippet(ci, ti)}
				title="Simpan test ini sebagai snippet">Snippet</button
			>
			<button class="btn-mini-danger" onclick={handleDelete} title="Hapus test">×</button
			>
		</div>
	</header>

	{#if !collapsed}
		<div class="mt-3 space-y-4">
			<!-- Metadata -->
			<div class="grid grid-cols-[110px_1fr] gap-2 items-start">
				<label
					for="fm-{ci}-{ti}-module"
					class="fe-label">Modul</label
				>
				<input
					id="fm-{ci}-{ti}-module"
					type="text"
					class="fe-input"
					value={String(currentValue('module', ''))}
					oninput={(e) =>
						schedule('module', (e.currentTarget as HTMLInputElement).value)}
				/>

				<label
					for="fm-{ci}-{ti}-desc"
					class="fe-label">Deskripsi</label
				>
				<textarea
					id="fm-{ci}-{ti}-desc"
					class="fe-input"
					rows="2"
					value={String(currentValue('description', ''))}
					oninput={(e) =>
						schedule('description', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>

				<label
					for="fm-{ci}-{ti}-exp"
					class="fe-label">Diharapkan</label
				>
				<textarea
					id="fm-{ci}-{ti}-exp"
					class="fe-input"
					rows="2"
					value={String(currentValue('expected', ''))}
					oninput={(e) =>
						schedule('expected', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>
			</div>

			<!-- Preconditions -->
			<div>
				<div class="flex items-center gap-2">
					<span class="pv-label">Prasyarat</span>
					<button class="btn-ghost" onclick={() => addListItem('preconditions')}
						>+ Baris</button
					>
				</div>
				<div class="mt-1 space-y-1">
					{#each listRows('preconditions') as _row, i (i)}
						<div class="flex items-center gap-1">
							<input
								type="text"
								class="fe-input flex-1"
								value={_row}
								oninput={(e) =>
									setListItem(
										'preconditions',
										i,
										(e.currentTarget as HTMLInputElement).value,
									)}
							/>
							<button class="btn-ghost" onclick={() => removeListItem('preconditions', i)}
								>×</button
							>
						</div>
					{/each}
				</div>
			</div>

			<!-- Steps -->
			<div>
				<div class="flex items-center gap-2">
					<span class="pv-label">Langkah</span>
					<button class="btn-ghost" onclick={() => addListItem('steps')}>+ Baris</button>
				</div>
				<div class="mt-1 space-y-1">
					{#each listRows('steps') as _row, i (i)}
						<div class="flex items-center gap-1">
							<input
								type="text"
								class="fe-input flex-1"
								value={_row}
								oninput={(e) =>
									setListItem(
										'steps',
										i,
										(e.currentTarget as HTMLInputElement).value,
									)}
							/>
							<button class="btn-ghost" onclick={() => removeListItem('steps', i)}>×</button
							>
						</div>
					{/each}
				</div>
			</div>

			<!-- Mode toggle -->
			<div>
				<p class="pv-label">Mode</p>
				<div class="mode-toggle mt-1">
					<button
						class={String(currentValue('mode', 'http')) === 'http'
							? 'mode-toggle-btn-active'
							: 'mode-toggle-btn'}
						onclick={() => void onModeSwitch(ci, ti, 'http')}>HTTP</button
					>
					<button
						class={String(currentValue('mode', 'http')) === 'command'
							? 'mode-toggle-btn-active'
							: 'mode-toggle-btn'}
						onclick={() => void onModeSwitch(ci, ti, 'command')}>Command</button
					>
				</div>
			</div>

			<!-- HTTP block -->
			{#if String(currentValue('mode', 'http')) === 'http'}
				<div class="space-y-2">
					<p class="pv-label">HTTP</p>
					<div class="grid grid-cols-[110px_1fr] gap-2 items-center">
						<label
							for="fm-{ci}-{ti}-method"
							class="fe-label">Method</label
						>
						<Select.Root
							type="single"
							value={String(currentValue('http.method', 'GET'))}
							onValueChange={(v) => schedule('http.method', v)}
						>
							<Select.Trigger
								id="fm-{ci}-{ti}-method"
								size="sm"
								class="h-auto w-full rounded border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 font-mono text-[12px] text-[var(--color-ink)] focus-visible:ring-[var(--color-brand)]"
							>
								{String(currentValue('http.method', 'GET'))}
							</Select.Trigger>
							<Select.Content>
								{#each HTTP_METHODS as m (m)}
									<Select.Item value={m} label={m}>{m}</Select.Item>
								{/each}
							</Select.Content>
						</Select.Root>

						<label
							for="fm-{ci}-{ti}-url"
							class="fe-label">URL</label
						>
						<input
							id="fm-{ci}-{ti}-url"
							type="text"
							class="fe-input"
							value={String(currentValue('http.url', ''))}
							oninput={(e) =>
								schedule('http.url', (e.currentTarget as HTMLInputElement).value)}
						/>
					</div>

					<div>
						<div class="flex items-center gap-2">
							<span class="pv-label">Headers</span>
							<button class="btn-ghost" onclick={addHeader}>+ Header</button>
						</div>
						<div class="mt-1 space-y-1">
							{#each Object.entries(currentHeaders()) as [k, v] (k)}
								<div class="flex items-center gap-1">
									<input
										type="text"
										list="fm-hdr-names"
										class="fe-input w-1/3"
										value={k}
										onchange={(e) =>
											renameHeader(
												k,
												(e.currentTarget as HTMLInputElement).value.trim(),
											)}
									/>
									<input
										type="text"
										list="fm-hval-{ci}-{ti}-{k}"
										class="fe-input flex-1"
										value={v}
										oninput={(e) =>
											setHeader(k, (e.currentTarget as HTMLInputElement).value)}
									/>
									<button class="btn-ghost" onclick={() => removeHeader(k)}>×</button>
									<datalist id="fm-hval-{ci}-{ti}-{k}">
										{#each headerValuesFor(k) as s (s)}
											<option value={s}></option>
										{/each}
									</datalist>
								</div>
							{/each}
						</div>
					</div>

					<div>
						<p class="pv-label">Body (JSON)</p>
						<textarea
							class="fe-input mt-1 w-full"
							rows="6"
							value={bodyAsJSON()}
							oninput={(e) => commitBody((e.currentTarget as HTMLTextAreaElement).value)}
						></textarea>
					</div>
				</div>
			{/if}

			<!-- Command block -->
			{#if String(currentValue('mode', 'http')) === 'command'}
				<div class="space-y-2">
					<p class="pv-label">Command</p>
					<div class="grid grid-cols-[110px_1fr] gap-2 items-center">
						<label
							for="fm-{ci}-{ti}-exec"
							class="fe-label">Executable</label
						>
						<input
							id="fm-{ci}-{ti}-exec"
							type="text"
							class="fe-input"
							value={String(currentValue('command.exec', ''))}
							oninput={(e) =>
								schedule('command.exec', (e.currentTarget as HTMLInputElement).value)}
						/>

						<label
							for="fm-{ci}-{ti}-cwd"
							class="fe-label">CWD (opsional)</label
						>
						<input
							id="fm-{ci}-{ti}-cwd"
							type="text"
							class="fe-input"
							value={String(currentValue('command.cwd', ''))}
							oninput={(e) =>
								schedule('command.cwd', (e.currentTarget as HTMLInputElement).value)}
						/>
					</div>

					<div>
						<div class="flex items-center gap-2">
							<span class="pv-label">Args</span>
							<button class="btn-ghost" onclick={addArg}>+ Arg</button>
						</div>
						<div class="mt-1 space-y-1">
							{#each currentArgs() as arg, i (i)}
								<div class="flex items-center gap-1">
									<input
										type="text"
										class="fe-input flex-1"
										value={arg}
										oninput={(e) =>
											setArg(i, (e.currentTarget as HTMLInputElement).value)}
									/>
									<button class="btn-ghost" onclick={() => removeArg(i)}>×</button>
								</div>
							{/each}
						</div>
					</div>

					<div>
						<div class="flex items-center gap-2">
							<span class="pv-label">Env</span>
							<button class="btn-ghost" onclick={addEnvKey}>+ Env</button>
						</div>
						<div class="mt-1 space-y-1">
							{#each Object.entries(currentEnv()) as [k, v] (k)}
								<div class="flex items-center gap-1">
									<input
										type="text"
										list="fm-env-names"
										class="fe-input w-1/3"
										value={k}
										onchange={(e) =>
											renameEnvKey(
												k,
												(e.currentTarget as HTMLInputElement).value.trim(),
											)}
									/>
									<input
										type="text"
										class="fe-input flex-1"
										value={v}
										oninput={(e) =>
											setEnvVal(k, (e.currentTarget as HTMLInputElement).value)}
									/>
									<button class="btn-ghost" onclick={() => removeEnvKey(k)}>×</button>
								</div>
							{/each}
						</div>
					</div>

					<div>
						<p class="pv-label">Stdin</p>
						<textarea
							class="fe-input mt-1 w-full"
							rows="3"
							value={String(currentValue('command.stdin', ''))}
							oninput={(e) =>
								schedule('command.stdin', (e.currentTarget as HTMLTextAreaElement).value)}
						></textarea>
					</div>
				</div>
			{/if}

			<!-- Params -->
			<div>
				<div class="flex items-center gap-2">
					<p class="pv-label">Params</p>
					<button class="btn-ghost" onclick={addParam}>+ Param</button>
				</div>
				<div class="space-y-1 mt-1">
					{#each paramRows() as row (row.name)}
						<div class="grid grid-cols-[1fr_100px_1fr_auto] gap-1 items-center">
							<input
								type="text"
								class="fe-input"
								value={row.name}
								onchange={(e) =>
									renameParam(
										row.name,
										(e.currentTarget as HTMLInputElement).value.trim(),
									)}
							/>
							<Select.Root
								type="single"
								value={row.type}
								onValueChange={(v) => setParamField(row.name, 'type', v)}
							>
								<Select.Trigger
									size="sm"
									class="h-auto w-full rounded border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 font-mono text-[12px] text-[var(--color-ink)] focus-visible:ring-[var(--color-brand)]"
								>
									{row.type}
								</Select.Trigger>
								<Select.Content>
									{#each PARAM_TYPES as t (t)}
										<Select.Item value={t} label={t}>{t}</Select.Item>
									{/each}
								</Select.Content>
							</Select.Root>
							<input
								type="text"
								placeholder="default"
								class="fe-input"
								value={row.default}
								oninput={(e) =>
									setParamField(
										row.name,
										'default',
										(e.currentTarget as HTMLInputElement).value,
									)}
							/>
							<button class="btn-ghost" onclick={() => removeParam(row.name)}>×</button>
						</div>
					{/each}
				</div>
			</div>

			<!-- Pre/post script -->
			<div>
				<p class="pv-label">Pre script</p>
				<textarea
					class="fe-input mt-1 w-full"
					rows="3"
					value={String(currentValue('pre_script', ''))}
					oninput={(e) =>
						schedule('pre_script', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>
			</div>
			<div>
				<p class="pv-label">Post script</p>
				<textarea
					class="fe-input mt-1 w-full"
					rows="3"
					value={String(currentValue('post_script', ''))}
					oninput={(e) =>
						schedule('post_script', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>
			</div>
		</div>
	{/if}
</article>

<datalist id="fm-hdr-names">
	{#each HTTP_HEADER_NAMES as s (s)}
		<option value={s}></option>
	{/each}
</datalist>
<datalist id="fm-env-names">
	{#each COMMON_ENV_KEYS as s (s)}
		<option value={s}></option>
	{/each}
</datalist>
