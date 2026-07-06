<script lang="ts">
	import type { LogEvent } from '$lib/bindings/github.com/alphanusa/uatron';

	let { lines }: { lines: LogEvent[] } = $props();

	let auto = $state<boolean>(true);
	let scroller: HTMLDivElement | null = $state(null);

	function pad2(n: number) {
		return String(n).padStart(2, '0');
	}
	function pad3(n: number) {
		return String(n).padStart(3, '0');
	}
	function fmtTS(ms: number) {
		const d = new Date(ms);
		return `${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}.${pad3(
			d.getMilliseconds(),
		)}`;
	}

	function kindClass(k: string): string {
		if (k === 'warn') return 'text-[var(--color-run)]';
		if (k === 'error') return 'text-[var(--color-fail)]';
		return 'text-[var(--color-ink)]';
	}
	// Subtle background tint so error/warn lines pop in a busy stream
	// without turning the log into a wall of color.
	function kindBg(k: string): string {
		if (k === 'error') return 'bg-[var(--color-fail-bg)]';
		if (k === 'warn') return 'bg-[var(--color-run-bg)]';
		return '';
	}

	// Auto-scroll to bottom on new lines when the user hasn't manually
	// scrolled up.
	$effect(() => {
		if (auto && scroller) {
			// Track dependency on the array length so this re-runs.
			void lines.length;
			queueMicrotask(() => {
				if (scroller) scroller.scrollTop = scroller.scrollHeight;
			});
		}
	});

	function onScroll() {
		if (!scroller) return;
		const near = scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 8;
		auto = near;
	}
</script>

<div
	bind:this={scroller}
	onscroll={onScroll}
	class="h-full overflow-auto p-2 font-mono text-[11px] leading-relaxed"
>
	{#if !lines.length}
		<p class="text-[var(--color-faint)]">Log kosong.</p>
	{:else}
		{#each lines as ln, i (i)}
			<div class="whitespace-pre-wrap px-1 rounded-sm {kindClass(ln.kind)} {kindBg(ln.kind)}">
				<span class="text-[var(--color-faint)]">[{fmtTS(ln.ts)}]</span>
				<span class="text-[var(--color-dim)]"
					>C{ln.chain_index + 1}·T{ln.test_index + 1}</span
				>
				<span class="text-[var(--color-accent-deep)]">{ln.phase}</span>
				<span>{ln.message}</span>
			</div>
		{/each}
	{/if}
</div>
