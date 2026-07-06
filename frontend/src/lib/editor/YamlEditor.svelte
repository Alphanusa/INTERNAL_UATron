<script lang="ts">
	import { onMount, onDestroy } from 'svelte';
	import { EditorState } from '@codemirror/state';
	import {
		EditorView,
		keymap,
		lineNumbers,
		drawSelection,
		highlightActiveLineGutter,
	} from '@codemirror/view';
	import { history, historyKeymap, defaultKeymap, indentWithTab } from '@codemirror/commands';
	import { yaml } from '@codemirror/lang-yaml';
	import {
		syntaxHighlighting,
		indentOnInput,
		bracketMatching,
		codeFolding,
		foldGutter,
		foldKeymap,
	} from '@codemirror/language';
	import { varsHighlighter } from './varsHighlight';
	import { uatronYamlTheme, uatronHighlightStyle } from './yamlTheme';

	// Wraps a CodeMirror 6 EditorView. The parent owns source truth —
	// this component pushes edits upward via onInput, and accepts
	// upstream replacements via the reactive `source` prop.
	let {
		source,
		onInput,
		onSave,
	}: {
		source: string;
		onInput: (next: string) => void;
		onSave: () => void;
	} = $props();

	let host: HTMLDivElement | null = $state(null);
	let view: EditorView | null = null;
	// Tracks the last text we ourselves pushed upstream, so the inbound
	// $effect below doesn't echo it back into the editor as a
	// replace-all (which would destroy caret + undo state). Seeded
	// inside onMount so Svelte's warning about capturing the initial
	// prop value doesn't fire — the runtime read happens after mount.
	let lastPushed = '';

	onMount(() => {
		if (!host) return;
		lastPushed = source;
		view = new EditorView({
			parent: host,
			state: EditorState.create({
				doc: source,
				extensions: [
					lineNumbers(),
					highlightActiveLineGutter(),
					history(),
					drawSelection(),
					// highlightActiveLine() dimatikan — background baris aktif
					// (--color-surface-alt) overlaps dengan
					// .cm-selectionBackground dan bikin selection "hilang" di
					// baris cursor. Gutter number highlight (dari
					// highlightActiveLineGutter di atas) sudah cukup jadi
					// visual anchor untuk cursor.
					bracketMatching(),
					indentOnInput(),
					// Code folding — chevrons in a dedicated gutter, plus the
					// standard Ctrl+Shift+[ / ] fold/unfold keys. lang-yaml
					// registers the necessary foldNodeProp on its syntax
					// tree so chains, tests, and any nested mapping fold
					// cleanly by indent.
					codeFolding(),
					foldGutter({
						openText: '▾',
						closedText: '▸',
					}),
					yaml(),
					syntaxHighlighting(uatronHighlightStyle),
					varsHighlighter,
					uatronYamlTheme,
					keymap.of([
						...defaultKeymap,
						...historyKeymap,
						...foldKeymap,
						indentWithTab,
						{
							key: 'Mod-s',
							preventDefault: true,
							run: () => {
								onSave();
								return true;
							},
						},
					]),
					EditorView.updateListener.of((u) => {
						if (u.docChanged) {
							const next = u.state.doc.toString();
							lastPushed = next;
							onInput(next);
						}
					}),
				],
			}),
		});
	});

	// Upstream source change (e.g. LoadYAML, mode switch reseed) —
	// mirror it into the editor. Skip if the incoming value is what we
	// just pushed to avoid a nuisance replace-all.
	$effect(() => {
		if (!view) return;
		if (source === lastPushed) return;
		const cur = view.state.doc.toString();
		if (cur === source) return;
		view.dispatch({ changes: { from: 0, to: cur.length, insert: source } });
		lastPushed = source;
	});

	onDestroy(() => {
		view?.destroy();
		view = null;
	});
</script>

<div bind:this={host} class="h-full min-h-0 overflow-hidden"></div>
