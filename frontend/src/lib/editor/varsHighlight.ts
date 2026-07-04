import {
	Decoration,
	type DecorationSet,
	EditorView,
	ViewPlugin,
	type ViewUpdate,
} from '@codemirror/view';
import { RangeSetBuilder } from '@codemirror/state';

// Custom `${namespace.key}` chip. Runs independent of the YAML grammar
// so it lights up inside strings, comments, or bare scalars — anywhere
// a template token can legitimately appear (Cek Step 11 #2).
const VAR_RE = /\$\{[^${}\n]+\}/g;
const varDeco = Decoration.mark({ class: 'cm-var-token' });

function buildDeco(view: EditorView): DecorationSet {
	const b = new RangeSetBuilder<Decoration>();
	for (const { from, to } of view.visibleRanges) {
		const text = view.state.doc.sliceString(from, to);
		VAR_RE.lastIndex = 0;
		let m: RegExpExecArray | null;
		while ((m = VAR_RE.exec(text)) !== null) {
			b.add(from + m.index, from + m.index + m[0].length, varDeco);
		}
	}
	return b.finish();
}

export const varsHighlighter = ViewPlugin.fromClass(
	class {
		decorations: DecorationSet;
		constructor(view: EditorView) {
			this.decorations = buildDeco(view);
		}
		update(u: ViewUpdate) {
			if (u.docChanged || u.viewportChanged) this.decorations = buildDeco(u.view);
		}
	},
	{ decorations: (v) => v.decorations },
);
