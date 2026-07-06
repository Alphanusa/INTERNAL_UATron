<script lang="ts">
	// Vertical drag-handle for a horizontally split grid. Parent owns
	// the fraction state; Splitter only emits deltas relative to its
	// container's width. Pointer capture keeps the drag alive even if
	// the cursor leaves the handle.
	let {
		onDrag,
	}: {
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
		onDrag(ev.movementX, rect.width);
	}
	function onPointerUp(ev: PointerEvent) {
		dragging = false;
		const el = ev.currentTarget as HTMLElement;
		el.releasePointerCapture(ev.pointerId);
	}
</script>

<div
	class="splitter-v {dragging ? 'splitter-drag' : ''}"
	onpointerdown={onPointerDown}
	onpointermove={onPointerMove}
	onpointerup={onPointerUp}
	role="separator"
	aria-orientation="vertical"
></div>
