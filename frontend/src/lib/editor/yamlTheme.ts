import { EditorView } from '@codemirror/view';
import { HighlightStyle } from '@codemirror/language';
import { tags as t } from '@lezer/highlight';

// Theme driven by the same CSS custom properties used across the rest of
// the app (see routes/layout.css). Swapping the theme block there
// (Step 15 dark mode) is all that's needed to reskin the editor — no
// edits to this file.
//
// isDark reads the light/dark hint at module-init from a data-theme
// attribute on <html>. A live toggle would need to re-instantiate the
// theme extension — out of scope for this turn.
const isDark =
	typeof document !== 'undefined' &&
	document.documentElement.dataset.theme === 'dark';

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
		'.cm-activeLineGutter': { background: 'var(--color-surface-alt)' },
		// Selection — deliberately NOT --color-accent-bg (that value
		// also backs the .cm-var-token chip; identical bg would merge
		// selection and chip into one pale blob, and low contrast
		// against --color-faint would hide comments). Semi-transparent
		// accent lets syntax color show through while still reading as
		// "selected".
		'.cm-selectionBackground': {
			background: 'color-mix(in srgb, var(--color-accent) 20%, transparent)',
		},
		'.cm-focused .cm-selectionBackground': {
			background: 'color-mix(in srgb, var(--color-accent) 28%, transparent)',
		},
		'::selection': {
			background: 'color-mix(in srgb, var(--color-accent) 20%, transparent)',
		},
		'.cm-cursor': { borderLeftColor: 'var(--color-accent)' },
		// ${namespace.key} chips — see varsHighlight.ts.
		'.cm-var-token': {
			background: 'var(--color-accent-bg)',
			color: 'var(--color-accent-deep)',
			borderRadius: '2px',
			padding: '0 2px',
		},
	},
	{ dark: isDark },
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
