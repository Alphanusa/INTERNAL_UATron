import { EditorView } from '@codemirror/view';
import { HighlightStyle } from '@codemirror/language';
import { tags as t } from '@lezer/highlight';

// Theme driven by the same CSS custom properties used across the rest of
// the app (see routes/layout.css). Swapping the theme block there
// (Step 15 dark mode) is all that's needed to reskin the editor — no
// edits to this file.
export const uatronYamlTheme = EditorView.theme(
	{
		'&': {
			height: '100%',
			fontFamily: 'var(--font-mono)',
			fontSize: '12.5px',
			background: 'var(--color-surface)',
			color: 'var(--color-ink)',
		},
		'.cm-scroller': { fontFamily: 'var(--font-mono)' },
		'.cm-content': { padding: '6px 0' },
		'.cm-gutters': {
			background: 'var(--color-surface-alt)',
			borderRight: '1px solid var(--color-border)',
			color: 'var(--color-faint)',
		},
		'.cm-activeLine': { background: 'var(--color-surface-alt)' },
		'.cm-activeLineGutter': { background: 'var(--color-surface-alt)' },
		'.cm-selectionBackground, ::selection': { background: 'var(--color-accent-bg)' },
		'.cm-cursor': { borderLeftColor: 'var(--color-accent)' },
		// ${namespace.key} chips — see varsHighlight.ts.
		'.cm-var-token': {
			background: 'var(--color-accent-bg)',
			color: 'var(--color-accent-deep)',
			borderRadius: '2px',
			padding: '0 2px',
		},
	},
	{ dark: false },
);

// Key / string / number / comment coloring so those four categories
// are visibly distinct (Cek Step 11 #2).
export const uatronHighlightStyle = HighlightStyle.define([
	{ tag: [t.propertyName, t.keyword], color: 'var(--color-accent-deep)', fontWeight: '600' },
	{ tag: t.string, color: 'var(--color-cmd)' },
	{ tag: [t.number, t.bool, t.null], color: 'var(--color-run)' },
	{ tag: t.comment, color: 'var(--color-faint)', fontStyle: 'italic' },
	{ tag: t.meta, color: 'var(--color-dim)' },
]);
