<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	// eslint-disable-next-line @typescript-eslint/ban-ts-comment
	// @ts-ignore: types provided by the wails runtime.
	import { Events } from '@wailsio/runtime';
	import {
		AppService,
		type LoadResult,
		type SessionState,
		type TestReport,
		type Verdict,
		type LogEvent,
		type EnvView,
		type RecentFile,
	} from '$lib/bindings/github.com/alphanusa/uatron';
	import Preview from '$lib/preview/Preview.svelte';
	import RunPanel from '$lib/run/RunPanel.svelte';
	import VarsInspector from '$lib/run/VarsInspector.svelte';
	import LogPanel from '$lib/run/LogPanel.svelte';
	import EnvSelector from '$lib/env/EnvSelector.svelte';
	import EnvManager from '$lib/env/EnvManager.svelte';
	import WelcomeOverlay from '$lib/welcome/WelcomeOverlay.svelte';
	import YamlEditor from '$lib/editor/YamlEditor.svelte';
	import FormEditor from '$lib/editor/FormEditor.svelte';
	import SnippetPalette from '$lib/snippet/SnippetPalette.svelte';
	import ExportDialog from '$lib/export/ExportDialog.svelte';
	import Splitter from '$lib/layout/Splitter.svelte';
	import type { ParseError, SnippetView } from '$lib/bindings/github.com/alphanusa/uatron';

	// --- Load / watcher state (shared with Preview) ---------------------
	let backend = $state<string>('...');
	let backendOk = $state<boolean>(false);
	let path = $state<string>('');
	let result = $state<LoadResult | null>(null);
	let lastValidResult = $state<LoadResult | null>(null);
	let loading = $state<boolean>(false);
	let callError = $state<string>('');
	let watching = $state<boolean>(false);

	// --- Run state ------------------------------------------------------
	type Mode = 'build' | 'run';
	let mode = $state<Mode>('run');
	let session = $state<SessionState | null>(null);
	// reports keyed by [ci][ti] — mirrors engine's index scheme.
	let reports = $state<Record<number, Record<number, TestReport>>>({});
	let logs = $state<LogEvent[]>([]);
	let runningChainIdx = $state<number | null>(null);
	let runningTestIdx = $state<number | null>(null);
	let inspectorChain = $state<number>(0);

	// Drawer + tabs.
	let drawerOpen = $state<boolean>(true);
	let activeTab = $state<'log' | 'lint' | 'error'>('lint');

	// Env manager modal.
	let showEnvManager = $state<boolean>(false);

	// Welcome overlay + recent files.
	let recent = $state<RecentFile[]>([]);
	let showWelcome = $state<boolean>(true);

	// About modal + zoom level. Zoom scales the entire app via CSS
	// custom property + `zoom`; Wails webview honors both. Clamp to
	// [0.6, 1.8] so the layout can't collapse or explode.
	let showAbout = $state<boolean>(false);
	let zoom = $state<number>(1);
	function setZoom(next: number) {
		zoom = Math.min(1.8, Math.max(0.6, Math.round(next * 100) / 100));
	}

	// Build editor state — separate from result.source so the user can
	// have unsaved edits without those bleeding into Preview/Run before
	// they parse valid.
	let editorSource = $state<string>('');
	let editorDirty = $state<boolean>(false);
	let editorError = $state<ParseError | null>(null);
	let saveStatus = $state<string>('');
	let parseTimer: number | null = null;
	let saveTimer: number | null = null;

	// Sub-toggle Form/Code di pane kiri mode Build.
	let subMode = $state<'form' | 'code'>('code');

	// Snippet palette state (Step 13).
	let snippets = $state<SnippetView[]>([]);
	let showSnippetPalette = $state<boolean>(false);
	let snippetTargetCI = $state<number>(0);

	// Export dialog state (Step 14).
	let showExportDialog = $state<boolean>(false);

	// Split-pane fractions + drawer height (Step 15/22). Hydrated from
	// SessionState.layout on mount; persisted via debounced
	// SaveLayoutPrefs on drag.
	let buildLeftFrac = $state<number>(0.5);
	let runLeftFrac = $state<number>(0.75);
	let drawerHeight = $state<number>(220);
	let layoutSaveTimer: number | null = null;

	let unsubChanged: (() => void) | null = null;
	let unsubLog: (() => void) | null = null;
	let unsubEnv: (() => void) | null = null;

	const LOG_CAP = 500;

	onMount(async () => {
		try {
			backend = await AppService.Ping();
			backendOk = backend === 'pong';
		} catch (e) {
			backend = 'unreachable';
			backendOk = false;
			console.error(e);
		}
		unsubChanged = Events.On(
			'uat:changed',
			(ev: { data?: unknown }) => {
				console.log('[UATron] uat:changed', ev?.data);
				// Skip silent reload while Build editor holds unsaved edits
				// — would otherwise stomp the buffer with disk contents.
				if (mode === 'build' && editorDirty) {
					console.warn('[UATron] uat:changed skipped — editor dirty');
					return;
				}
				void load({ silent: true });
			},
		) as unknown as () => void;
		unsubLog = Events.On('run:log', (ev: { data?: LogEvent | LogEvent[] }) => {
			const payload = ev?.data;
			if (!payload) return;
			const arr = Array.isArray(payload) ? payload : [payload];
			logs = [...logs, ...arr];
			if (logs.length > LOG_CAP) logs = logs.slice(logs.length - LOG_CAP);
		}) as unknown as () => void;
		unsubEnv = Events.On('env:changed', () => {
			void refreshSession();
		}) as unknown as () => void;

		// Boot: hydrate recent list; if a document was previously open,
		// auto-open the top entry and default to Run mode (plan §14).
		try {
			recent = await AppService.RecentFiles();
		} catch (e) {
			console.warn('[UATron] RecentFiles failed', e);
		}
		if (recent.length && recent[0].path) {
			path = recent[0].path;
			showWelcome = false;
			mode = 'run';
			await load({ silent: true });
		}
	});

	onDestroy(() => {
		try {
			unsubChanged?.();
		} catch {
			/* noop */
		}
		try {
			unsubLog?.();
		} catch {
			/* noop */
		}
		try {
			unsubEnv?.();
		} catch {
			/* noop */
		}
		void AppService.UnwatchYAML().catch(() => {});
	});

	async function load(opts: { silent?: boolean } = {}) {
		if (!opts.silent) loading = true;
		callError = '';
		try {
			const r = await AppService.LoadYAML(path);
			result = r;
			if (r?.model && !r.error) {
				lastValidResult = r;
			}
			try {
				await AppService.WatchYAML(path);
				watching = true;
			} catch (werr) {
				console.warn('[UATron] WatchYAML failed', werr);
				watching = false;
			}
			// A fresh Load rebuilds the engine on the backend; refresh
			// session state to pick up cleared verdicts / vars.
			await refreshSession();
			reports = {};
			try {
				recent = await AppService.RecentFiles();
			} catch {
				/* noop */
			}
		} catch (e) {
			callError = String(e);
			result = null;
		} finally {
			loading = false;
		}
	}

	async function refreshSession() {
		try {
			session = await AppService.SessionState();
			if (session && inspectorChain >= (result?.model?.chains?.length ?? 0)) {
				inspectorChain = 0;
			}
		} catch (e) {
			console.warn('[UATron] SessionState failed', e);
		}
	}

	// Auto-switch drawer to Error when a parse error appears.
	$effect(() => {
		if (result?.error) activeTab = 'error';
		else if (activeTab === 'error') activeTab = 'lint';
	});

	// Hydrate layout fractions from session on first arrival. The
	// conditional guards against every SessionState refresh re-stomping
	// the user's mid-drag fraction.
	let layoutHydrated = false;
	$effect(() => {
		if (layoutHydrated) return;
		if (!session?.layout) return;
		buildLeftFrac = session.layout.build_left_frac || 0.5;
		runLeftFrac = session.layout.run_left_frac || 0.75;
		drawerHeight = session.layout.drawer_height || 220;
		layoutHydrated = true;
	});

	function clampFrac(v: number): number {
		if (v < 0.15) return 0.15;
		if (v > 0.85) return 0.85;
		return v;
	}
	function onBuildResize(deltaPx: number, containerPx: number) {
		if (containerPx <= 0) return;
		buildLeftFrac = clampFrac(buildLeftFrac + deltaPx / containerPx);
		schedulePersistLayout();
	}
	function onRunResize(deltaPx: number, containerPx: number) {
		if (containerPx <= 0) return;
		runLeftFrac = clampFrac(runLeftFrac + deltaPx / containerPx);
		schedulePersistLayout();
	}
	// Drag UP = negative deltaY = drawer grows. Clamp match backend.
	function onDrawerResize(deltaPx: number, _containerPx: number) {
		const next = drawerHeight - deltaPx;
		drawerHeight = Math.min(720, Math.max(60, next));
		schedulePersistLayout();
	}
	function schedulePersistLayout() {
		if (layoutSaveTimer !== null) clearTimeout(layoutSaveTimer);
		layoutSaveTimer = setTimeout(() => {
			layoutSaveTimer = null;
			void AppService.SaveLayoutPrefs({
				build_left_frac: buildLeftFrac,
				run_left_frac: runLeftFrac,
				drawer_height: drawerHeight,
			}).catch((e) => console.warn('[UATron] SaveLayoutPrefs', e));
		}, 400) as unknown as number;
	}

	const lintCount = $derived(result?.lint?.length ?? 0);
	const hasError = $derived(!!result?.error);
	const previewModel = $derived(result?.model ?? lastValidResult?.model ?? null);

	function storeReport(rep: TestReport) {
		const ci = rep.chain_index;
		const ti = rep.test_index;
		const nextChain = { ...(reports[ci] ?? {}), [ti]: rep };
		reports = { ...reports, [ci]: nextChain };
	}

	async function runTest(ci: number, ti: number) {
		runningChainIdx = ci;
		runningTestIdx = ti;
		try {
			const rep = await AppService.RunTest(ci, ti);
			if (rep) storeReport(rep);
		} catch (e) {
			console.error('[UATron] RunTest', e);
		} finally {
			runningChainIdx = null;
			runningTestIdx = null;
			await refreshSession();
		}
	}

	async function runChain(ci: number) {
		runningChainIdx = ci;
		runningTestIdx = null;
		try {
			const rep = await AppService.RunChain(ci);
			if (rep) {
				for (const t of rep.tests) storeReport(t);
			}
		} catch (e) {
			console.error('[UATron] RunChain', e);
		} finally {
			runningChainIdx = null;
			runningTestIdx = null;
			await refreshSession();
		}
	}

	async function runFrom(ci: number, ti: number) {
		runningChainIdx = ci;
		runningTestIdx = ti;
		try {
			const rep = await AppService.RunFrom(ci, ti);
			if (rep) {
				for (const t of rep.tests) storeReport(t);
			}
		} catch (e) {
			console.error('[UATron] RunFrom', e);
		} finally {
			runningChainIdx = null;
			runningTestIdx = null;
			await refreshSession();
		}
	}

	async function runAll() {
		runningChainIdx = -1; // sentinel: "some chain is running"
		try {
			const rep = await AppService.RunAll();
			if (rep) {
				for (const chain of rep.chains) {
					for (const t of chain.tests) storeReport(t);
				}
			}
		} catch (e) {
			console.error('[UATron] RunAll', e);
		} finally {
			runningChainIdx = null;
			runningTestIdx = null;
			await refreshSession();
		}
	}

	async function resetChain(ci: number) {
		try {
			await AppService.ResetChain(ci);
		} catch (e) {
			console.error('[UATron] ResetChain', e);
		}
		reports = { ...reports, [ci]: {} };
		await refreshSession();
	}

	async function resetAll() {
		try {
			await AppService.ResetAll();
		} catch (e) {
			console.error('[UATron] ResetAll', e);
		}
		reports = {};
		await refreshSession();
	}

	async function setVerdict(ci: number, ti: number, value: string, note: string) {
		try {
			await AppService.SetVerdict(ci, ti, value, note);
		} catch (e) {
			console.error('[UATron] SetVerdict', e);
			return;
		}
		// Optimistic update to session.verdicts so the UI reflects the
		// change without a round-trip.
		const cur: SessionState = session ?? emptySession();
		const cv: Record<number, Verdict> = { ...(cur.verdicts?.[ci] ?? {}) };
		if (value === '' && note === '') {
			delete cv[ti];
		} else {
			cv[ti] = { value, note, at: new Date().toISOString() };
		}
		session = { ...cur, verdicts: { ...(cur.verdicts ?? {}), [ci]: cv } };
	}

	async function setChainParam(ci: number, name: string, value: unknown) {
		try {
			await AppService.SetChainParam(ci, name, value);
		} catch (e) {
			console.error('[UATron] SetChainParam', e);
			return;
		}
		const cur: SessionState = session ?? emptySession();
		const cp: Record<string, unknown> = { ...(cur.chain_params?.[ci] ?? {}), [name]: value };
		session = { ...cur, chain_params: { ...(cur.chain_params ?? {}), [ci]: cp } };
	}

	function clearLog() {
		logs = [];
	}

	function emptySession(): SessionState {
		return {
			chain_params: {},
			verdicts: {},
			vars: {},
			reports: {},
			global: {},
			env_name: 'default',
			env_id: '',
			envs: [],
			global_decl: {},
			dirty: false,
			cached_in: 'project',
			path: '',
			layout: { build_left_frac: 0.5, run_left_frac: 0.75, drawer_height: 220 },
		};
	}

	// --- Editor plumbing (Build mode) ----------------------------------

	// Seed editor buffer from freshly loaded source. Runs on every
	// successful LoadYAML / ParseBuffer success — but only replace when
	// the buffer isn't dirty, so a mid-typing reload doesn't stomp on
	// the user.
	$effect(() => {
		const src = result?.source;
		if (src === undefined) return;
		if (editorDirty) return;
		if (src === editorSource) return;
		editorSource = src;
		editorError = result?.error ?? null;
	});

	async function onEditorInput(next: string) {
		editorSource = next;
		editorDirty = true;

		if (parseTimer !== null) clearTimeout(parseTimer);
		parseTimer = setTimeout(async () => {
			parseTimer = null;
			try {
				const r = await AppService.ParseBuffer(next);
				if (r.error) {
					editorError = r.error;
					// Keep lastValidResult / Preview showing the last valid
					// model (Cek Step 11 #3).
				} else {
					editorError = null;
					// Preserve the user's raw input as the canonical
					// source. Backend r.source is goccy's re-serialized
					// AST — often differs from `next` by trailing
					// newlines / whitespace normalization. If we let that
					// stale-looking source into result, the seed $effect
					// below stomps editorSource the moment editorDirty
					// clears after autosave, and YamlEditor's inbound
					// dispatch resets scroll + cursor to (0, 0). Preview
					// reads .model only, so the source substitution has
					// no visible effect there.
					result = { ...r, source: next };
					lastValidResult = { ...r, source: next };
				}
			} catch (e) {
				console.error('[UATron] ParseBuffer', e);
			}
		}, 300) as unknown as number;

		if (saveTimer !== null) clearTimeout(saveTimer);
		saveTimer = setTimeout(() => {
			saveTimer = null;
			if (editorError === null) void doSave(false);
		}, 1000) as unknown as number;
	}

	async function triggerSave() {
		if (editorError) {
			saveStatus = 'perbaiki error dulu';
			setTimeout(() => (saveStatus = ''), 2000);
			return;
		}
		await doSave(true);
	}

	async function doSave(manual: boolean) {
		try {
			await AppService.SaveSource(editorSource);
			editorDirty = false;
			saveStatus = manual ? 'tersimpan' : 'autosave';
			setTimeout(() => (saveStatus = ''), 1500);
			await refreshSession();
		} catch (e) {
			const msg = String(e);
			if (/read-only|permission denied|EROFS|EACCES/i.test(msg)) {
				const alt = window.prompt(
					'File tak bisa ditulis (read-only). Save As ke path baru:',
					path,
				);
				if (alt) {
					try {
						await AppService.SaveYAMLAs(alt);
						await AppService.SaveSource(editorSource);
						path = alt;
						editorDirty = false;
						saveStatus = 'Save As sukses';
						setTimeout(() => (saveStatus = ''), 1500);
					} catch (e2) {
						alert(`Save As gagal: ${e2}`);
					}
				}
			} else {
				alert(`Save gagal: ${msg}`);
			}
		}
	}

	// --- Form editor patch handler --------------------------------------

	// FormEditor emits (ci, ti, subPath, value); we forward to backend
	// PatchTestField which mutates the AST + persists. Response carries
	// the fresh source + model — adopt both so Code editor buffer stays
	// in sync (user isn't looking at it while in Form).
	function adoptResult(r: LoadResult | null, okStatus: string) {
		if (!r) return;
		if (r.error) {
			saveStatus = `error: ${r.error.reason}`;
			setTimeout(() => (saveStatus = ''), 2500);
			return;
		}
		result = r;
		lastValidResult = r;
		editorSource = r.source ?? '';
		editorDirty = false;
		editorError = null;
		saveStatus = okStatus;
		setTimeout(() => (saveStatus = ''), 1500);
	}

	async function onFormPatch(ci: number, ti: number, subPath: string, value: unknown) {
		try {
			const r = await AppService.PatchTestField(ci, ti, subPath, JSON.stringify(value));
			adoptResult(r, 'tersimpan');
		} catch (e) {
			console.error('[UATron] PatchTestField', e);
		}
	}

	async function onFormModeSwitch(ci: number, ti: number, newMode: string) {
		try {
			const r = await AppService.PatchTestMode(ci, ti, newMode);
			adoptResult(r, 'mode switched');
		} catch (e) {
			console.error('[UATron] PatchTestMode', e);
		}
	}

	async function onFormChainPatch(ci: number, subPath: string, value: unknown) {
		try {
			const r = await AppService.PatchChainField(ci, subPath, JSON.stringify(value));
			adoptResult(r, 'tersimpan');
		} catch (e) {
			console.error('[UATron] PatchChainField', e);
		}
	}

	async function onFormAddChain(name: string) {
		try {
			const r = await AppService.AddChain(name);
			adoptResult(r, 'chain ditambah');
		} catch (e) {
			console.error('[UATron] AddChain', e);
		}
	}

	async function onFormDeleteChain(ci: number) {
		try {
			const r = await AppService.DeleteChain(ci);
			adoptResult(r, 'chain dihapus');
		} catch (e) {
			console.error('[UATron] DeleteChain', e);
		}
	}

	async function onFormAddTest(ci: number, id: string, name: string) {
		try {
			const r = await AppService.AddTest(ci, id, name);
			adoptResult(r, 'test ditambah');
		} catch (e) {
			console.error('[UATron] AddTest', e);
		}
	}

	async function onFormDeleteTest(ci: number, ti: number) {
		try {
			const r = await AppService.DeleteTest(ci, ti);
			adoptResult(r, 'test dihapus');
		} catch (e) {
			console.error('[UATron] DeleteTest', e);
		}
	}

	// --- Snippet library (Step 13) ---------------------------------------

	async function refreshSnippets() {
		try {
			snippets = await AppService.Snippets();
		} catch (e) {
			console.warn('[UATron] Snippets', e);
		}
	}

	async function onFormSaveSnippet(ci: number, ti: number) {
		const name = window.prompt('Nama snippet:', 'New snippet');
		if (name === null || !name.trim()) return;
		const description = window.prompt('Deskripsi (opsional):', '') ?? '';
		try {
			await AppService.SaveTestAsSnippet(ci, ti, name.trim(), description.trim());
			await refreshSnippets();
			saveStatus = 'snippet disimpan';
			setTimeout(() => (saveStatus = ''), 1500);
		} catch (e) {
			alert(`Save snippet gagal: ${e}`);
		}
	}

	async function onFormOpenSnippetPalette(ci: number) {
		snippetTargetCI = ci;
		await refreshSnippets();
		showSnippetPalette = true;
	}

	async function onSnippetInsert(id: string) {
		try {
			const r = await AppService.InsertSnippet(snippetTargetCI, id);
			adoptResult(r, 'snippet inserted');
			showSnippetPalette = false;
		} catch (e) {
			console.error('[UATron] InsertSnippet', e);
		}
	}

	async function onSnippetDelete(id: string) {
		if (!window.confirm('Hapus snippet?')) return;
		try {
			await AppService.DeleteSnippet(id);
			await refreshSnippets();
		} catch (e) {
			console.error('[UATron] DeleteSnippet', e);
		}
	}

	// --- Export (Step 14) ---------------------------------------------

	async function onExport(redact: boolean) {
		try {
			const r = await AppService.Export(redact);
			// Trigger browser download via Blob URL — no native file
			// dialog needed, works cross-platform under Wails WebKit.
			const blob = new Blob([r.content], { type: 'text/html' });
			const url = URL.createObjectURL(blob);
			const a = document.createElement('a');
			a.href = url;
			a.download = r.filename;
			document.body.appendChild(a);
			a.click();
			document.body.removeChild(a);
			URL.revokeObjectURL(url);
			showExportDialog = false;
			saveStatus = 'exported';
			setTimeout(() => (saveStatus = ''), 1500);
		} catch (e) {
			alert(`Export gagal: ${e}`);
		}
	}

	// --- Welcome / New / Open ------------------------------------------

	async function openFromWelcome(p: string) {
		path = p;
		showWelcome = false;
		mode = 'run';
		await load();
	}

	// Toolbar: Open file — launch native picker, then load.
	async function toolbarOpen() {
		try {
			const p = await AppService.OpenFileDialog();
			if (!p) return;
			path = p;
			showWelcome = false;
			mode = 'run';
			await load();
		} catch (e) {
			alert(`Open gagal: ${e}`);
		}
	}

	// Toolbar: Save As — pick a target then save current source there.
	async function toolbarSaveAs() {
		try {
			const p = await AppService.SaveFileDialogAs();
			if (!p) return;
			await AppService.SaveYAMLAs(p);
			path = p;
			try {
				await AppService.WatchYAML(p);
				watching = true;
			} catch {
				watching = false;
			}
			saveStatus = 'saved as';
			setTimeout(() => (saveStatus = ''), 1500);
			try {
				recent = await AppService.RecentFiles();
			} catch {
				/* noop */
			}
		} catch (e) {
			alert(`Save As gagal: ${e}`);
		}
	}

	function toolbarInspect() {
		void AppService.OpenDevTools().catch((e) =>
			console.warn('[UATron] OpenDevTools', e),
		);
	}

	async function toolbarExit() {
		if (session?.dirty || editorDirty) {
			if (!window.confirm('Ada perubahan belum tersimpan. Tetap keluar?')) return;
		}
		try {
			await AppService.Quit();
		} catch (e) {
			console.warn('[UATron] Quit', e);
		}
	}

	async function newProject(p: string) {
		path = p;
		showWelcome = false;
		mode = 'build';
		callError = '';
		loading = true;
		try {
			const r = await AppService.NewProject(p);
			result = r;
			if (r?.model && !r.error) lastValidResult = r;
			try {
				await AppService.WatchYAML(p);
				watching = true;
			} catch {
				watching = false;
			}
			await refreshSession();
			reports = {};
			try {
				recent = await AppService.RecentFiles();
			} catch {
				/* noop */
			}
		} catch (e) {
			callError = String(e);
		} finally {
			loading = false;
		}
	}

	async function forgetRecent(p: string) {
		try {
			await AppService.ForgetRecent(p);
			recent = await AppService.RecentFiles();
		} catch (e) {
			console.warn('[UATron] ForgetRecent', e);
		}
	}

	async function saveYaml() {
		try {
			await AppService.SaveYAML();
		} catch (e) {
			const msg = String(e);
			if (/read-only|permission denied|EROFS|EACCES/i.test(msg)) {
				const alt = window.prompt(
					'File tak bisa ditulis (read-only). Save As ke path baru:',
					path,
				);
				if (alt) {
					try {
						await AppService.SaveYAMLAs(alt);
						path = alt;
					} catch (e2) {
						alert(`SaveYAMLAs gagal: ${e2}`);
					}
				}
			} else {
				alert(`SaveYAML gagal: ${msg}`);
			}
		}
		await refreshSession();
	}

	// --- Env actions ---------------------------------------------------

	async function activateEnv(id: string) {
		try {
			await AppService.SetActiveEnv(id);
			reports = {};
		} catch (e) {
			console.error('[UATron] SetActiveEnv', e);
		}
		// env:changed event will trigger refreshSession.
	}

	async function createEnv(name: string) {
		await AppService.CreateEnv(name);
	}

	async function renameEnv(id: string, name: string) {
		await AppService.RenameEnv(id, name);
	}

	async function deleteEnv(id: string) {
		await AppService.DeleteEnv(id);
		reports = {};
	}

	function setEnvGlobal(id: string, key: string, value: unknown) {
		// Optimistic update: patch session.envs (and session.global when
		// the edit targets the active env) before firing the backend
		// call. Without this, `env:changed` → refreshSession() re-hydrates
		// EnvManager's `values` prop with the stale server value while
		// the user is still typing, which snaps the input's displayed
		// value back to the pre-edit state.
		if (session) {
			const nextEnvs = session.envs.map((e) =>
				e.id === id ? { ...e, global: { ...e.global, [key]: value } } : e,
			);
			const nextGlobal =
				id === session.env_id
					? { ...session.global, [key]: value }
					: session.global;
			session = { ...session, envs: nextEnvs, global: nextGlobal };
		}
		void AppService.SetEnvGlobal(id, key, value).catch((e) => {
			console.error('[UATron] SetEnvGlobal', e);
		});
	}
</script>

<div
	class="flex h-screen flex-col bg-[var(--color-surface)] text-[var(--color-ink)] font-sans"
	style="zoom: {zoom};"
>
	<!-- Toolbar row: logo · file actions · view actions · exit -->
	<header
		class="flex items-center gap-1 border-b border-[var(--color-border)] px-3 py-1.5 shrink-0 bg-[var(--color-surface-alt)]"
	>
		<span class="font-mono text-[14px] font-semibold text-[var(--color-ink)] pr-3">
			UA<span class="text-[var(--color-accent)]">Tron</span>
		</span>
		<button class="tb-btn" onclick={toolbarOpen} title="Buka uat.yml">
			<span aria-hidden="true">📂</span> Open
		</button>
		<button
			class="tb-btn"
			onclick={toolbarSaveAs}
			disabled={!result?.model}
			title="Simpan sebagai file lain"
		>
			<span aria-hidden="true">💾</span> Save As
		</button>
		<button
			class="tb-btn"
			onclick={() => (showExportDialog = true)}
			disabled={!result?.model}
			title="Export UAT report (HTML)"
		>
			<span aria-hidden="true">↗</span> Export
		</button>
		<span class="tb-sep"></span>
		<button class="tb-btn" onclick={() => (showAbout = true)} title="Tentang UATron">
			<span aria-hidden="true">ℹ</span> About
		</button>
		<button class="tb-btn" onclick={toolbarInspect} title="Buka developer tools">
			<span aria-hidden="true">🔍</span> Inspect
		</button>
		<span class="tb-sep"></span>
		<div class="tb-zoom" title="Zoom">
			<button onclick={() => setZoom(zoom - 0.1)} aria-label="Zoom out">−</button>
			<span>{Math.round(zoom * 100)}%</span>
			<button onclick={() => setZoom(zoom + 0.1)} aria-label="Zoom in">+</button>
			<button onclick={() => setZoom(1)} aria-label="Reset zoom" title="Reset zoom">⤾</button>
		</div>
		<span class="tb-sep"></span>
		<button class="tb-btn-danger" onclick={toolbarExit} title="Keluar dari UATron">
			<span aria-hidden="true">✕</span> Exit
		</button>

		<div class="ml-auto flex items-center gap-2">
			<div class="mode-toggle">
				<button
					class={mode === 'build' ? 'mode-toggle-btn-active' : 'mode-toggle-btn'}
					onclick={() => (mode = 'build')}>Build</button
				>
				<button
					class={mode === 'run' ? 'mode-toggle-btn-active' : 'mode-toggle-btn'}
					onclick={() => {
						mode = 'run';
						activeTab = 'log';
						drawerOpen = true;
						void refreshSession();
					}}>Run</button
				>
			</div>
			<EnvSelector
				envs={session?.envs ?? []}
				activeId={session?.env_id ?? ''}
				decl={session?.global_decl ?? {}}
				onActivate={activateEnv}
				onManage={() => (showEnvManager = true)}
			/>
			<div
				class="flex items-center gap-1 text-[11px] font-mono {backendOk
					? 'text-[var(--color-pass)]'
					: 'text-[var(--color-fail)]'}"
				title="Backend health"
			>
				<span
					class="h-1.5 w-1.5 rounded-full {backendOk
						? 'bg-[var(--color-pass)]'
						: 'bg-[var(--color-fail)]'}"
				></span>
				{backend}
			</div>
		</div>
	</header>

	<!-- Status strip: file path, dirty dot, cache warnings, watching -->
	{#if path || session?.cached_in === 'userdata'}
		<div
			class="flex items-center gap-3 border-b border-[var(--color-border)] px-4 py-1 bg-[var(--color-surface)] text-[11px] font-mono text-[var(--color-dim)]"
		>
			{#if path}
				<span class="truncate" title={path}>{path}</span>
			{/if}
			{#if session?.dirty}
				<span
					class="inline-flex items-center gap-1 text-[var(--color-run)]"
					title="Perubahan belum tersimpan"
				>
					<span class="h-1.5 w-1.5 rounded-full bg-[var(--color-run)]"></span>
					unsaved
				</span>
			{/if}
			{#if session?.cached_in === 'userdata'}
				<span
					class="rounded bg-[var(--color-run-bg)] text-[var(--color-run)] px-1.5 py-0.5"
					title="Cache env disimpan di direktori userdata (folder project read-only)."
				>
					userdata cache
				</span>
			{/if}
			<span class="ml-auto">autosave · cache env</span>
			<span
				class="inline-flex items-center gap-1 {watching
					? 'text-[var(--color-pass)]'
					: 'text-[var(--color-faint)]'}"
				title={watching
					? 'File watcher aktif; ubah file dan Preview refresh otomatis.'
					: 'File tidak sedang di-watch.'}
			>
				<span
					class="h-1.5 w-1.5 rounded-full {watching
						? 'bg-[var(--color-pass)]'
						: 'bg-[var(--color-faint)]'}"
				></span>
				watching: {watching ? '✓' : '✗'}
			</span>
		</div>
	{/if}

	{#if showEnvManager}
		<EnvManager
			envs={session?.envs ?? []}
			activeId={session?.env_id ?? ''}
			decl={session?.global_decl ?? {}}
			onClose={() => (showEnvManager = false)}
			onActivate={activateEnv}
			onCreate={createEnv}
			onRename={renameEnv}
			onDelete={deleteEnv}
			onSetGlobal={setEnvGlobal}
		/>
	{/if}

	{#if showExportDialog}
		<ExportDialog
			onClose={() => (showExportDialog = false)}
			{onExport}
		/>
	{/if}

	{#if showSnippetPalette}
		<SnippetPalette
			{snippets}
			onClose={() => (showSnippetPalette = false)}
			onInsert={onSnippetInsert}
			onDelete={onSnippetDelete}
		/>
	{/if}

	{#if showWelcome}
		<WelcomeOverlay
			{recent}
			onNew={newProject}
			onOpen={openFromWelcome}
			onForget={forgetRecent}
		/>
	{/if}

	<!-- Main -->
	<main class="flex-1 min-h-0 overflow-hidden bg-[var(--color-surface)]">
		{#if callError}
			<div class="p-4">
				<div class="rounded-md border border-[var(--color-fail)] bg-[var(--color-fail-bg)] p-3">
					<p class="text-[12px] font-medium text-[var(--color-fail)]">Call gagal</p>
					<pre class="mt-2 text-[11.5px] font-mono whitespace-pre-wrap">{callError}</pre>
				</div>
			</div>
		{:else if mode === 'build'}
			<div
				class="h-full grid min-h-0"
				style="grid-template-columns: {buildLeftFrac}fr 4px {1 - buildLeftFrac}fr;"
			>
				<div class="min-h-0 flex flex-col">
					<div
						class="flex items-center gap-2 px-3 py-1.5 border-b border-[var(--color-border)] bg-[var(--color-surface-alt)] shrink-0"
					>
						<div class="mode-toggle">
							<button
								class={subMode === 'form' ? 'mode-toggle-btn-active' : 'mode-toggle-btn'}
								onclick={() => (subMode = 'form')}>Form</button
							>
							<button
								class={subMode === 'code' ? 'mode-toggle-btn-active' : 'mode-toggle-btn'}
								onclick={() => (subMode = 'code')}>Code</button
							>
						</div>
						{#if editorDirty && subMode === 'code'}
							<span
								class="h-1.5 w-1.5 rounded-full bg-[var(--color-run)]"
								title="Belum tersimpan"
							></span>
						{/if}
						{#if saveStatus}
							<span
								class="text-[10.5px] font-mono text-[var(--color-faint)]"
								>{saveStatus}</span
							>
						{/if}
						<div class="ml-auto flex items-center gap-1">
							{#if subMode === 'code'}
								<button class="btn-ghost" onclick={triggerSave} title="Simpan (⌘/Ctrl+S)"
									>Save</button
								>
							{/if}
						</div>
					</div>
					<div class="flex-1 min-h-0">
						{#if subMode === 'form'}
							<FormEditor
								model={previewModel}
								onPatch={onFormPatch}
								onModeSwitch={onFormModeSwitch}
								onChainPatch={onFormChainPatch}
								onAddChain={onFormAddChain}
								onDeleteChain={onFormDeleteChain}
								onAddTest={onFormAddTest}
								onDeleteTest={onFormDeleteTest}
								onSaveSnippet={onFormSaveSnippet}
								onOpenSnippetPalette={onFormOpenSnippetPalette}
							/>
						{:else}
							<YamlEditor
								source={editorSource}
								onInput={onEditorInput}
								onSave={triggerSave}
							/>
						{/if}
					</div>
					{#if editorError && subMode === 'code'}
						<div
							class="border-t border-[var(--color-fail)] bg-[var(--color-fail-bg)] px-3 py-2 text-[11.5px] font-mono shrink-0"
						>
							<span class="text-[var(--color-fail)]">Parse error</span>
							<span class="ml-2"
								>{editorError.path}:{editorError.line}:{editorError.col}</span
							>
							<span class="ml-2 text-[var(--color-dim)]">— {editorError.reason}</span>
						</div>
					{/if}
				</div>
				<Splitter onDrag={onBuildResize} />
				<div class="min-h-0 overflow-auto">
					<Preview model={previewModel} />
				</div>
			</div>
		{:else}
			<div
				class="h-full grid min-h-0"
				style="grid-template-columns: {runLeftFrac}fr 4px {1 - runLeftFrac}fr;"
			>
				<div class="overflow-auto">
					<RunPanel
						model={previewModel}
						{reports}
						verdicts={session?.verdicts ?? {}}
						chainParams={session?.chain_params ?? {}}
						{runningChainIdx}
						{runningTestIdx}
						onRunAll={runAll}
						onResetAll={resetAll}
						onRunChain={runChain}
						onResetChain={resetChain}
						onRunTest={runTest}
						onRunFrom={runFrom}
						onVerdict={setVerdict}
						onSetChainParam={setChainParam}
					/>
				</div>
				<Splitter onDrag={onRunResize} />
				<VarsInspector
					model={previewModel}
					bind:selectedChain={inspectorChain}
					vars={session?.vars ?? {}}
					globals={session?.global ?? {}}
					chainParams={session?.chain_params ?? {}}
					envName={session?.env_name ?? 'default'}
				/>
			</div>
		{/if}
	</main>

	<!-- Drawer + resize handle. Splitter only when the drawer is open;
	     when collapsed to 36px there's nothing to resize. -->
	{#if drawerOpen}
		<Splitter orientation="horizontal" onDrag={onDrawerResize} />
	{/if}
	<section
		class="border-t border-[var(--color-border)] bg-[var(--color-surface-alt)] flex flex-col"
		style="height: {drawerOpen ? `${drawerHeight}px` : '36px'};"
	>
		<div class="flex items-center gap-1 border-b border-[var(--color-border)] px-3 h-9 shrink-0">
			<button
				class="rounded px-2 py-1 text-[11.5px] font-mono uppercase tracking-wider {activeTab ===
				'log'
					? 'bg-[var(--color-surface)] text-[var(--color-ink)] border border-[var(--color-border)]'
					: 'text-[var(--color-dim)] hover:text-[var(--color-ink)]'}"
				onclick={() => {
					activeTab = 'log';
					drawerOpen = true;
				}}
			>
				Log
				{#if logs.length}
					<span class="ml-1 text-[10px] text-[var(--color-faint)]">{logs.length}</span>
				{/if}
			</button>
			<button
				class="rounded px-2 py-1 text-[11.5px] font-mono uppercase tracking-wider {activeTab ===
				'lint'
					? 'bg-[var(--color-surface)] text-[var(--color-ink)] border border-[var(--color-border)]'
					: 'text-[var(--color-dim)] hover:text-[var(--color-ink)]'}"
				onclick={() => {
					activeTab = 'lint';
					drawerOpen = true;
				}}
			>
				Lint
				{#if lintCount > 0}
					<span
						class="ml-1 rounded-full bg-[var(--color-fail-bg)] px-1.5 text-[10px] text-[var(--color-fail)]"
						>{lintCount}</span
					>
				{/if}
			</button>
			{#if hasError}
				<button
					class="rounded px-2 py-1 text-[11.5px] font-mono uppercase tracking-wider {activeTab ===
					'error'
						? 'bg-[var(--color-fail-bg)] text-[var(--color-fail)] border border-[var(--color-fail)]'
						: 'text-[var(--color-fail)] hover:brightness-90'}"
					onclick={() => {
						activeTab = 'error';
						drawerOpen = true;
					}}
				>
					Error
				</button>
			{/if}
			{#if activeTab === 'log' && logs.length}
				<button
					class="ml-2 rounded px-2 py-1 text-[11px] font-mono text-[var(--color-dim)] hover:text-[var(--color-ink)]"
					onclick={clearLog}
					title="Clear log">Clear</button
				>
			{/if}
			<button
				class="ml-auto rounded px-2 py-1 text-[11.5px] font-mono text-[var(--color-dim)] hover:text-[var(--color-ink)]"
				onclick={() => (drawerOpen = !drawerOpen)}
				title={drawerOpen ? 'Collapse drawer' : 'Expand drawer'}
			>
				{drawerOpen ? '▼' : '▲'}
			</button>
		</div>

		{#if drawerOpen}
			<div class="flex-1 overflow-hidden">
				{#if activeTab === 'log'}
					<LogPanel lines={logs} />
				{:else if activeTab === 'lint'}
					<div class="h-full overflow-auto p-3">
						{#if result?.lint?.length}
							<ul class="space-y-1.5">
								{#each result.lint as iss, i (i)}
									<li
										class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-2.5 text-[12px]"
									>
										<div class="flex items-center gap-2">
											<span
												class="rounded px-1.5 py-0.5 text-[10.5px] font-mono {iss.severity ===
												'error'
													? 'bg-[var(--color-fail-bg)] text-[var(--color-fail)]'
													: 'bg-[var(--color-run-bg)] text-[var(--color-run)]'}">{iss.severity}</span
											>
											<span class="font-mono text-[11px] text-[var(--color-dim)]">{iss.rule}</span>
											<span class="ml-auto font-mono text-[11px] text-[var(--color-faint)]"
												>L{iss.line}:{iss.col}</span
											>
										</div>
										<p class="mt-1">{iss.message}</p>
										{#if iss.path}
											<p class="mt-0.5 font-mono text-[10.5px] text-[var(--color-faint)]">
												{iss.path}
											</p>
										{/if}
									</li>
								{/each}
							</ul>
						{:else if result && !result.error}
							<p class="text-[12px] text-[var(--color-dim)]">Tidak ada issue.</p>
						{:else}
							<p class="text-[12px] text-[var(--color-faint)]">—</p>
						{/if}
					</div>
				{:else if activeTab === 'error'}
					<div class="h-full overflow-auto p-3">
						{#if result?.error}
							<div
								class="rounded-md border border-[var(--color-fail)] bg-[var(--color-fail-bg)] p-3"
							>
								<p class="font-mono text-[11.5px]">
									{result.error.path}:{result.error.line}:{result.error.col}
								</p>
								<p class="mt-1 text-[12px]">{result.error.reason}</p>
								{#if result.error.annotated}
									<pre
										class="mt-2 overflow-auto rounded bg-white/70 p-2 text-[11px] font-mono">{result.error.annotated}</pre>
								{/if}
							</div>
						{/if}
					</div>
				{/if}
			</div>
		{/if}
	</section>

	{#if showAbout}
		<div
			class="fixed inset-0 z-50 flex items-center justify-center bg-black/40 p-6"
			role="dialog"
			aria-modal="true"
			tabindex="-1"
			onclick={() => (showAbout = false)}
			onkeydown={(e) => {
				if (e.key === 'Escape') showAbout = false;
			}}
		>
			<!-- svelte-ignore a11y_click_events_have_key_events -->
			<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
			<div
				class="w-[480px] max-w-full rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-6 space-y-3"
				role="document"
				onclick={(e) => e.stopPropagation()}
			>
				<div class="flex items-center gap-3">
					<div
						class="h-9 w-9 rounded-md bg-[var(--color-accent)] grid place-items-center text-white font-mono font-semibold"
					>
						UA
					</div>
					<div>
						<p class="text-[16px] font-semibold">UATron</p>
						<p class="text-[11.5px] text-[var(--color-dim)]">
							UAT orchestration untuk tester manusia
						</p>
					</div>
				</div>
				<p class="text-[12.5px] text-[var(--color-dim)] leading-relaxed">
					Skenario acceptance test yang mencampur perintah <code class="font-mono">command</code>
					dan panggilan <code class="font-mono">http</code>, dinilai sendiri oleh tester
					(Pass / Failed / Skip).
				</p>
				<dl class="text-[11.5px] font-mono grid grid-cols-[80px_1fr] gap-y-1">
					<dt class="text-[var(--color-faint)]">backend</dt>
					<dd class={backendOk ? 'text-[var(--color-pass)]' : 'text-[var(--color-fail)]'}>
						{backend}
					</dd>
					<dt class="text-[var(--color-faint)]">zoom</dt>
					<dd>{Math.round(zoom * 100)}%</dd>
					{#if session?.env_name}
						<dt class="text-[var(--color-faint)]">env</dt>
						<dd>{session.env_name}</dd>
					{/if}
				</dl>
				<div class="flex justify-end pt-2">
					<button class="btn-ghost" onclick={() => (showAbout = false)}>Tutup</button>
				</div>
			</div>
		</div>
	{/if}
</div>
