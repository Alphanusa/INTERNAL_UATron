<script lang="ts">
	import type { Config, Test } from '$lib/bindings/github.com/alphanusa/uatron';
	import {
		HTTP_HEADER_NAMES,
		headerValuesFor,
		COMMON_ENV_KEYS,
	} from './comboboxSuggestions';

	// Form editor untuk satu Test — mode-aware (http vs command), plus
	// metadata / params / pre-post script. Parent panggilan `onPatch`
	// mengarah ke AppService.PatchTestField untuk edit scalar dan
	// wholesale map/list replace. Draft lokal pakai pola sama dengan
	// EnvGlobalForm (Turn 11 flicker fix): dirty[k] disimpan lokal
	// sampai `values` dari parent match — anti-flicker + anti-stomp.
	let {
		model,
		onPatch,
		onModeSwitch,
		onChainPatch,
		onAddChain,
		onDeleteChain,
		onAddTest,
		onDeleteTest,
		onSaveSnippet,
		onOpenSnippetPalette,
	}: {
		model: Config | null;
		onPatch: (ci: number, ti: number, subPath: string, value: unknown) => Promise<void>;
		onModeSwitch: (ci: number, ti: number, newMode: string) => Promise<void>;
		onChainPatch: (ci: number, subPath: string, value: unknown) => Promise<void>;
		onAddChain: (name: string) => Promise<void>;
		onDeleteChain: (ci: number) => Promise<void>;
		onAddTest: (ci: number, id: string, name: string) => Promise<void>;
		onDeleteTest: (ci: number, ti: number) => Promise<void>;
		onSaveSnippet: (ci: number, ti: number) => Promise<void>;
		onOpenSnippetPalette: (ci: number) => Promise<void>;
	} = $props();

	// Selected chain + test coordinates. Kept independent so switching
	// chain doesn't collapse the test dropdown to a global list.
	let selectedCI = $state<number>(0);
	let selectedTI = $state<number>(0);

	// Draft chain-scope dirty (rename input), keyed by chain subPath.
	let chainTimers = $state<Record<string, number>>({});
	let chainDirty = $state<Record<string, unknown>>({});

	// Debounce timers + dirty drafts, keyed by subPath.
	let timers = $state<Record<string, number>>({});
	let dirty = $state<Record<string, unknown>>({});

	const chainOptions = $derived.by(() => {
		if (!model) return [] as { label: string; ci: number }[];
		return model.chains.map((chain, ci) => ({
			label: `C${ci + 1} · ${chain.name || '(no name)'}`,
			ci,
		}));
	});

	const testOptions = $derived.by(() => {
		if (!model) return [] as { label: string; ci: number; ti: number }[];
		const chain = model.chains[selectedCI];
		if (!chain) return [];
		return chain.tests.map((test, ti) => ({
			label: `${test.id || `T${ti + 1}`} · ${test.name || '(no name)'}`,
			ci: selectedCI,
			ti,
		}));
	});

	// Clamp seleksi kalau chain/test count berubah (delete / reload).
	$effect(() => {
		if (!model || !model.chains.length) return;
		if (selectedCI >= model.chains.length) {
			selectedCI = model.chains.length - 1;
		}
		const chain = model.chains[selectedCI];
		if (chain && selectedTI >= chain.tests.length) {
			selectedTI = Math.max(0, chain.tests.length - 1);
		}
	});

	const selectedChain = $derived.by(() => {
		if (!model) return null;
		return model.chains[selectedCI] ?? null;
	});

	const selectedTest = $derived.by<Test | null>(() => {
		if (!model) return null;
		const chain = model.chains[selectedCI];
		if (!chain) return null;
		return chain.tests[selectedTI] ?? null;
	});

	// Field getter dengan fallback dirty → model → default. Path adalah
	// "name", "http.method", "command.exec", dst.
	function currentValue(subPath: string, fallback: unknown): unknown {
		if (subPath in dirty) return dirty[subPath];
		if (!selectedTest) return fallback;
		const parts = subPath.split('.');
		let node: unknown = selectedTest;
		for (const p of parts) {
			if (node == null || typeof node !== 'object') return fallback;
			node = (node as Record<string, unknown>)[p];
		}
		return node ?? fallback;
	}

	// Reactive dirty clear — pola sama EnvGlobalForm.
	$effect(() => {
		const keys = Object.keys(dirty);
		if (!keys.length) return;
		if (!selectedTest) return;
		let changed = false;
		const next: Record<string, unknown> = {};
		for (const k of keys) {
			const parts = k.split('.');
			let node: unknown = selectedTest;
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
			// Structural compare via JSON — cukup untuk map/array kecil.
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
				void onPatch(selectedCI, selectedTI, subPath, value);
				timers = Object.fromEntries(
					Object.entries(timers).filter(([k]) => k !== subPath),
				);
			}, delay) as unknown as number,
		};
	}

	// Chain-scope schedule — debounced patch untuk chain.name / dst.
	function chainCurrentValue(subPath: string, fallback: unknown): unknown {
		if (subPath in chainDirty) return chainDirty[subPath];
		if (!selectedChain) return fallback;
		const parts = subPath.split('.');
		let node: unknown = selectedChain;
		for (const p of parts) {
			if (node == null || typeof node !== 'object') return fallback;
			node = (node as Record<string, unknown>)[p];
		}
		return node ?? fallback;
	}

	$effect(() => {
		const keys = Object.keys(chainDirty);
		if (!keys.length) return;
		if (!selectedChain) return;
		let changed = false;
		const next: Record<string, unknown> = {};
		for (const k of keys) {
			const parts = k.split('.');
			let node: unknown = selectedChain;
			for (const p of parts) {
				if (node == null || typeof node !== 'object') {
					node = undefined;
					break;
				}
				node = (node as Record<string, unknown>)[p];
			}
			if (JSON.stringify(node) === JSON.stringify(chainDirty[k])) {
				changed = true;
				continue;
			}
			next[k] = chainDirty[k];
		}
		if (changed) chainDirty = next;
	});

	function chainSchedule(subPath: string, value: unknown, delay = 300) {
		chainDirty = { ...chainDirty, [subPath]: value };
		const prev = chainTimers[subPath];
		if (prev !== undefined) clearTimeout(prev);
		chainTimers = {
			...chainTimers,
			[subPath]: setTimeout(() => {
				void onChainPatch(selectedCI, subPath, value);
				chainTimers = Object.fromEntries(
					Object.entries(chainTimers).filter(([k]) => k !== subPath),
				);
			}, delay) as unknown as number,
		};
	}

	// Add / Delete actions.
	async function handleAddChain() {
		const name = window.prompt('Nama chain baru:');
		if (!name) return;
		await onAddChain(name.trim());
	}
	async function handleDeleteChain() {
		if (!selectedChain) return;
		if (!(model && model.chains.length > 1)) {
			window.alert('Tidak bisa menghapus chain terakhir.');
			return;
		}
		if (!window.confirm(`Hapus chain "${selectedChain.name}"?`)) return;
		await onDeleteChain(selectedCI);
	}
	async function handleAddTest() {
		// Nama saja — id di-generate backend (TC-{chain}-{seq}).
		const name = window.prompt('Nama test:', 'New test');
		if (name === null) return;
		await onAddTest(selectedCI, '', name.trim());
	}
	async function handleDeleteTest() {
		if (!selectedTest) return;
		if (!window.confirm(`Hapus test "${selectedTest.id}"?`)) return;
		await onDeleteTest(selectedCI, selectedTI);
	}

	// Immediate variant untuk aksi Add/Remove — bukan debounce ketikan.
	function pushNow(subPath: string, value: unknown) {
		if (timers[subPath] !== undefined) clearTimeout(timers[subPath]);
		timers = Object.fromEntries(Object.entries(timers).filter(([k]) => k !== subPath));
		dirty = { ...dirty, [subPath]: value };
		void onPatch(selectedCI, selectedTI, subPath, value);
	}

	// --- Headers helpers (http) ---

	function currentHeaders(): Record<string, string> {
		const v = currentValue('http.headers', {});
		return (v as Record<string, string>) ?? {};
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

	// --- Args helpers (command) ---

	function currentArgs(): string[] {
		const v = currentValue('command.args', []);
		return (v as string[]) ?? [];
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
		const arr = currentArgs().filter((_, idx) => idx !== i);
		pushNow('command.args', arr);
	}

	// --- Env helpers (command) ---

	function currentEnv(): Record<string, string> {
		const v = currentValue('command.env', {});
		return (v as Record<string, string>) ?? {};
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

	// --- Params helpers (mode-agnostic) ---
	type ParamRow = { name: string; type: string; default: string; description: string };
	const PARAM_TYPES = ['text', 'password', 'number', 'boolean', 'select'];

	function currentParams(): Record<string, unknown> {
		const v = currentValue('params', {});
		return (v as Record<string, unknown>) ?? {};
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
			const parsed = JSON.parse(raw);
			schedule('http.body', parsed);
		} catch {
			// Kalau bukan JSON valid, kirim mentah sebagai string.
			schedule('http.body', raw);
		}
	}

	function listRows(subPath: 'preconditions' | 'steps'): string[] {
		const v = currentValue(subPath, []);
		return (v as string[]) ?? [];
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
</script>

{#if !model || !model.chains.length}
	<div class="h-full overflow-auto p-4 space-y-3">
		<p class="text-[13px] text-[var(--color-dim)] text-center">
			Belum ada chain. Buat chain dulu.
		</p>
		<div class="flex justify-center">
			<button class="btn-run" onclick={handleAddChain}>+ Chain</button>
		</div>
	</div>
{:else}
	<div class="h-full overflow-auto p-4 space-y-4">
		<!-- Chain picker + add/delete -->
		<div class="flex items-center gap-2">
			<label
				for="fm-chain"
				class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
				>Chain</label
			>
			<select
				id="fm-chain"
				class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
				onchange={(e) => {
					selectedCI = parseInt((e.currentTarget as HTMLSelectElement).value, 10);
					selectedTI = 0;
					dirty = {};
					chainDirty = {};
				}}
			>
				{#each chainOptions as opt (opt.ci)}
					<option value={opt.ci} selected={opt.ci === selectedCI}>{opt.label}</option>
				{/each}
			</select>
			<button class="btn-ghost" onclick={handleAddChain} title="Tambah chain">+ Chain</button>
			<button
				class="btn-ghost"
				onclick={handleDeleteChain}
				disabled={!model || model.chains.length <= 1}
				title="Hapus chain">× Chain</button
			>
		</div>

		<!-- Chain rename -->
		{#if selectedChain}
			<div class="flex items-center gap-2">
				<label
					for="fm-chain-name"
					class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
					>Nama chain</label
				>
				<input
					id="fm-chain-name"
					type="text"
					class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					value={String(chainCurrentValue('name', ''))}
					oninput={(e) => chainSchedule('name', (e.currentTarget as HTMLInputElement).value)}
				/>
			</div>
		{/if}

		<!-- Test picker + add/delete -->
		<div class="flex items-center gap-2 pt-2 border-t border-[var(--color-border)]">
			<label
				for="fm-test"
				class="text-[10.5px] font-mono uppercase tracking-[0.12em] text-[var(--color-dim)]"
				>Test</label
			>
			<select
				id="fm-test"
				class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
				disabled={!testOptions.length}
				onchange={(e) => {
					selectedTI = parseInt((e.currentTarget as HTMLSelectElement).value, 10);
					dirty = {};
				}}
			>
				{#if !testOptions.length}
					<option>(kosong)</option>
				{:else}
					{#each testOptions as opt (opt.ci + ':' + opt.ti)}
						<option value={opt.ti} selected={opt.ti === selectedTI}>{opt.label}</option>
					{/each}
				{/if}
			</select>
			<button class="btn-ghost" onclick={handleAddTest} title="Tambah test">+ Test</button>
			<button
				class="btn-ghost"
				onclick={handleDeleteTest}
				disabled={!selectedTest}
				title="Hapus test">× Test</button
			>
		</div>

		<!-- Snippet actions -->
		<div class="flex items-center gap-2 -mt-2">
			<button
				class="btn-ghost"
				onclick={() => void onOpenSnippetPalette(selectedCI)}
				title="Buka palette snippet">Insert snippet</button
			>
			<button
				class="btn-ghost"
				onclick={() => void onSaveSnippet(selectedCI, selectedTI)}
				disabled={!selectedTest}
				title="Simpan test ini sebagai snippet">Save snippet</button
			>
		</div>

		{#if !selectedTest}
			<div class="p-6 text-center text-[13px] text-[var(--color-faint)]">
				Belum ada test di chain ini. Tekan <strong>+ Test</strong> untuk memulai.
			</div>
		{:else}

		<!-- Metadata -->
		<section class="space-y-2">
			<p class="pv-label">Metadata</p>
			<div class="grid grid-cols-[120px_1fr] gap-2 items-start">
				<label for="fm-name" class="text-[11.5px] font-mono text-[var(--color-dim)] pt-1">Nama</label>
				<input
					id="fm-name"
					type="text"
					class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					value={String(currentValue('name', ''))}
					oninput={(e) => schedule('name', (e.currentTarget as HTMLInputElement).value)}
				/>

				<label for="fm-module" class="text-[11.5px] font-mono text-[var(--color-dim)] pt-1">Modul</label>
				<input
					id="fm-module"
					type="text"
					class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					value={String(currentValue('module', ''))}
					oninput={(e) => schedule('module', (e.currentTarget as HTMLInputElement).value)}
				/>

				<label for="fm-desc" class="text-[11.5px] font-mono text-[var(--color-dim)] pt-1"
					>Deskripsi</label
				>
				<textarea
					id="fm-desc"
					class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					rows="2"
					value={String(currentValue('description', ''))}
					oninput={(e) => schedule('description', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>

				<label for="fm-exp" class="text-[11.5px] font-mono text-[var(--color-dim)] pt-1"
					>Diharapkan</label
				>
				<textarea
					id="fm-exp"
					class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					rows="2"
					value={String(currentValue('expected', ''))}
					oninput={(e) => schedule('expected', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>
			</div>

			<!-- Preconditions -->
			<div>
				<div class="flex items-center gap-2">
					<span class="pv-label">Prasyarat</span>
					<button class="btn-ghost" onclick={() => addListItem('preconditions')}>+ Baris</button>
				</div>
				<div class="mt-1 space-y-1">
					{#each listRows('preconditions') as _row, i (i)}
						<div class="flex items-center gap-1">
							<input
								type="text"
								class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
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
								class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
								value={_row}
								oninput={(e) =>
									setListItem('steps', i, (e.currentTarget as HTMLInputElement).value)}
							/>
							<button class="btn-ghost" onclick={() => removeListItem('steps', i)}>×</button>
						</div>
					{/each}
				</div>
			</div>
		</section>

		<!-- Mode toggle -->
		<section class="space-y-2">
			<p class="pv-label">Mode</p>
			<div class="mode-toggle">
				<button
					class={String(currentValue('mode', 'http')) === 'http'
						? 'mode-toggle-btn-active'
						: 'mode-toggle-btn'}
					onclick={() => void onModeSwitch(selectedCI, selectedTI, 'http')}
				>
					HTTP
				</button>
				<button
					class={String(currentValue('mode', 'http')) === 'command'
						? 'mode-toggle-btn-active'
						: 'mode-toggle-btn'}
					onclick={() => void onModeSwitch(selectedCI, selectedTI, 'command')}
				>
					Command
				</button>
			</div>
		</section>

		<!-- HTTP block -->
		{#if String(currentValue('mode', 'http')) === 'http'}
			<section class="space-y-2">
				<p class="pv-label">HTTP</p>
				<div class="grid grid-cols-[120px_1fr] gap-2 items-center">
					<label for="fm-method" class="text-[11.5px] font-mono text-[var(--color-dim)]"
						>Method</label
					>
					<select
						id="fm-method"
						class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
						value={String(currentValue('http.method', 'GET'))}
						onchange={(e) => schedule('http.method', (e.currentTarget as HTMLSelectElement).value)}
					>
						{#each HTTP_METHODS as m (m)}
							<option value={m}>{m}</option>
						{/each}
					</select>

					<label for="fm-url" class="text-[11.5px] font-mono text-[var(--color-dim)]">URL</label>
					<input
						id="fm-url"
						type="text"
						class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
						value={String(currentValue('http.url', ''))}
						oninput={(e) => schedule('http.url', (e.currentTarget as HTMLInputElement).value)}
					/>
				</div>

				<!-- Headers -->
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
									class="w-1/3 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
									value={k}
									onchange={(e) =>
										renameHeader(k, (e.currentTarget as HTMLInputElement).value.trim())}
								/>
								<input
									type="text"
									list="fm-hval-{k}"
									class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
									value={v}
									oninput={(e) => setHeader(k, (e.currentTarget as HTMLInputElement).value)}
								/>
								<button class="btn-ghost" onclick={() => removeHeader(k)}>×</button>
								<datalist id="fm-hval-{k}">
									{#each headerValuesFor(k) as s (s)}
										<option value={s}></option>
									{/each}
								</datalist>
							</div>
						{/each}
					</div>
					<datalist id="fm-hdr-names">
						{#each HTTP_HEADER_NAMES as s (s)}
							<option value={s}></option>
						{/each}
					</datalist>
				</div>

				<!-- Body -->
				<div>
					<p class="pv-label">Body (JSON)</p>
					<textarea
						class="mt-1 w-full rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
						rows="6"
						value={bodyAsJSON()}
						oninput={(e) => commitBody((e.currentTarget as HTMLTextAreaElement).value)}
					></textarea>
				</div>
			</section>
		{/if}

		<!-- Command block -->
		{#if String(currentValue('mode', 'http')) === 'command'}
			<section class="space-y-2">
				<p class="pv-label">Command</p>
				<div class="grid grid-cols-[120px_1fr] gap-2 items-center">
					<label for="fm-exec" class="text-[11.5px] font-mono text-[var(--color-dim)]"
						>Executable</label
					>
					<input
						id="fm-exec"
						type="text"
						class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
						value={String(currentValue('command.exec', ''))}
						oninput={(e) => schedule('command.exec', (e.currentTarget as HTMLInputElement).value)}
					/>

					<label for="fm-cwd" class="text-[11.5px] font-mono text-[var(--color-dim)]"
						>CWD (opsional)</label
					>
					<input
						id="fm-cwd"
						type="text"
						class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
						value={String(currentValue('command.cwd', ''))}
						oninput={(e) => schedule('command.cwd', (e.currentTarget as HTMLInputElement).value)}
					/>
				</div>

				<!-- Args -->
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
									class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
									value={arg}
									oninput={(e) => setArg(i, (e.currentTarget as HTMLInputElement).value)}
								/>
								<button class="btn-ghost" onclick={() => removeArg(i)}>×</button>
							</div>
						{/each}
					</div>
				</div>

				<!-- Env -->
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
									class="w-1/3 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
									value={k}
									onchange={(e) =>
										renameEnvKey(k, (e.currentTarget as HTMLInputElement).value.trim())}
								/>
								<input
									type="text"
									class="flex-1 rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
									value={v}
									oninput={(e) => setEnvVal(k, (e.currentTarget as HTMLInputElement).value)}
								/>
								<button class="btn-ghost" onclick={() => removeEnvKey(k)}>×</button>
							</div>
						{/each}
					</div>
					<datalist id="fm-env-names">
						{#each COMMON_ENV_KEYS as s (s)}
							<option value={s}></option>
						{/each}
					</datalist>
				</div>

				<div>
					<p class="pv-label">Stdin</p>
					<textarea
						class="mt-1 w-full rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
						rows="3"
						value={String(currentValue('command.stdin', ''))}
						oninput={(e) => schedule('command.stdin', (e.currentTarget as HTMLTextAreaElement).value)}
					></textarea>
				</div>
			</section>
		{/if}

		<!-- Params -->
		<section class="space-y-2">
			<div class="flex items-center gap-2">
				<p class="pv-label">Params</p>
				<button class="btn-ghost" onclick={addParam}>+ Param</button>
			</div>
			<div class="space-y-1">
				{#each paramRows() as row (row.name)}
					<div class="grid grid-cols-[1fr_100px_1fr_auto] gap-1 items-center">
						<input
							type="text"
							class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
							value={row.name}
							onchange={(e) => renameParam(row.name, (e.currentTarget as HTMLInputElement).value.trim())}
						/>
						<select
							class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
							value={row.type}
							onchange={(e) =>
								setParamField(row.name, 'type', (e.currentTarget as HTMLSelectElement).value)}
						>
							{#each PARAM_TYPES as t (t)}
								<option value={t}>{t}</option>
							{/each}
						</select>
						<input
							type="text"
							placeholder="default"
							class="rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12.5px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
							value={row.default}
							oninput={(e) =>
								setParamField(row.name, 'default', (e.currentTarget as HTMLInputElement).value)}
						/>
						<button class="btn-ghost" onclick={() => removeParam(row.name)}>×</button>
					</div>
				{/each}
			</div>
		</section>

		<!-- Pre/post script -->
		<section class="space-y-2">
			<div>
				<p class="pv-label">Pre script</p>
				<textarea
					class="mt-1 w-full rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					rows="3"
					value={String(currentValue('pre_script', ''))}
					oninput={(e) => schedule('pre_script', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>
			</div>
			<div>
				<p class="pv-label">Post script</p>
				<textarea
					class="mt-1 w-full rounded border border-[var(--color-border)] bg-[var(--color-surface)] px-2 py-1 text-[12px] font-mono focus:outline-none focus:ring-2 focus:ring-[var(--color-accent)]"
					rows="3"
					value={String(currentValue('post_script', ''))}
					oninput={(e) => schedule('post_script', (e.currentTarget as HTMLTextAreaElement).value)}
				></textarea>
			</div>
		</section>
		{/if}
	</div>
{/if}
