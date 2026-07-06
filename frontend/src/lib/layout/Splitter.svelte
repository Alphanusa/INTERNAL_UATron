<script lang="ts">
	// Drag-handle for a two-pane split. Parent owns the size state;
	// Splitter emits deltas relative to its container along the axis
	// implied by orientation. Pointer capture keeps the drag alive
	// even if the cursor leaves the handle.
	//
	// orientation='vertical' — 4px column between two side-by-side panes;
	//   deltaPx is movementX, containerPx is container width.
	// orientation='horizontal' — 4px row between two stacked panes;
	//   deltaPx is movementY, containerPx is container height.
	let {
		orientation = 'vertical',
		onDrag,
	}: {
		orientation?: 'vertical' | 'horizontal';
		onDrag: (deltaPx: number, containerPx: number) => void;
	} = $props();

	let dragging = $state(false);
	let container: HTMLElement | null = null;

	function onPointerDown(ev: PointerEvent) {
		const el = ev.currentTarget as HTMLElement;
		container = el.parentElement;
		dragging = true;
		el.setPointerCapture(ev.pointerId);
	}
	function onPointerMove(ev: PointerEvent) {
		if (!dragging || !container) return;
		const rect = container.getBoundingClientRect();
		if (orientation === 'vertical') {
			onDrag(ev.movementX, rect.width);
		} else {
			onDrag(ev.movementY, rect.height);
		}
	}
	function onPointerUp(ev: PointerEvent) {
		dragging = false;
		const el = ev.currentTarget as HTMLElement;
		el.releasePointerCapture(ev.pointerId);
	}
</script>

<div
	class="{orientation === 'vertical' ? 'splitter-v' : 'splitter-h'}
		{dragging ? 'splitter-drag' : ''}"
	onpointerdown={onPointerDown}
	onpointermove={onPointerMove}
	onpointerup={onPointerUp}
	role="separator"
	aria-orientation={orientation}
></div>
