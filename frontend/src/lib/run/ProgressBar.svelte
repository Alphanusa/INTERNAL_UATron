<script lang="ts">
	// One flex row of colored segments. `segments` is a flat array of
	// verdict states in test order; the caller flattens across chains
	// for the overall bar, or feeds a single chain's slice for the
	// per-chain mini bar.
	type Segment = 'pass' | 'failed' | 'skip' | 'idle' | 'run';
	let { segments }: { segments: Segment[] } = $props();

	function cls(s: Segment) {
		if (s === 'pass') return 'progress-seg-pass';
		if (s === 'failed') return 'progress-seg-fail';
		if (s === 'skip') return 'progress-seg-skip';
		if (s === 'run') return 'progress-seg-fail'; // running not tracked yet; reserved
		return 'progress-seg-idle';
	}
</script>

<div class="flex items-stretch gap-0.5">
	{#if !segments.length}
		<div class="progress-seg-idle flex-1"></div>
	{:else}
		{#each segments as s, i (i)}
			<div class="{cls(s)} flex-1"></div>
		{/each}
	{/if}
</div>
