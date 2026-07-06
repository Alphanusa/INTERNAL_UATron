<script lang="ts">
	import type {
		Config,
		TestReport,
		Verdict,
	} from '$lib/bindings/github.com/alphanusa/uatron';
	import ChainRun from './ChainRun.svelte';
	import ProgressBar from './ProgressBar.svelte';

	let {
		model,
		reports,
		verdicts,
		chainParams,
		runningChainIdx,
		runningTestIdx,
		onRunAll,
		onResetAll,
		onRunChain,
		onResetChain,
		onRunTest,
		onRunFrom,
		onVerdict,
		onSetChainParam,
	}: {
		model: Config | null;
		reports: Record<number, Record<number, TestReport>>;
		verdicts: Record<number, Record<number, Verdict>>;
		chainParams: Record<number, Record<string, unknown>>;
		runningChainIdx: number | null;
		runningTestIdx: number | null;
		onRunAll: () => void;
		onResetAll: () => void;
		onRunChain: (ci: number) => void;
		onResetChain: (ci: number) => void;
		onRunTest: (ci: number, ti: number) => void;
		onRunFrom: (ci: number, ti: number) => void;
		onVerdict: (ci: number, ti: number, value: string, note: string) => void;
		onSetChainParam: (ci: number, name: string, value: unknown) => void;
	} = $props();

	const overallSegments = $derived.by(() => {
		if (!model) return [] as Array<'pass' | 'failed' | 'skip' | 'idle'>;
		const out: Array<'pass' | 'failed' | 'skip' | 'idle'> = [];
		for (let ci = 0; ci < model.chains.length; ci++) {
			for (let ti = 0; ti < model.chains[ci].tests.length; ti++) {
				const v = verdicts?.[ci]?.[ti]?.value;
				if (v === 'pass') out.push('pass');
				else if (v === 'failed') out.push('failed');
				else if (v === 'skip') out.push('skip');
				else out.push('idle');
			}
		}
		return out;
	});

	// Collapse All / Expand All broadcast. Bump-per-click nonce; each
	// ChainRun + TestRun $effect watches these and updates its own
	// collapsed state.
	let collapseNonce = $state<number>(0);
	let expandNonce = $state<number>(0);
	function collapseAll() {
		collapseNonce += 1;
	}
	function expandAll() {
		expandNonce += 1;
	}

	const stats = $derived.by(() => {
		let pass = 0,
			failed = 0,
			skip = 0,
			judged = 0,
			total = 0;
		if (!model) return { pass, failed, skip, judged, total };
		for (let ci = 0; ci < model.chains.length; ci++) {
			for (let ti = 0; ti < model.chains[ci].tests.length; ti++) {
				total++;
				const v = verdicts?.[ci]?.[ti]?.value;
				if (!v) continue;
				judged++;
				if (v === 'pass') pass++;
				else if (v === 'failed') failed++;
				else if (v === 'skip') skip++;
			}
		}
		return { pass, failed, skip, judged, total };
	});
</script>

{#if !model}
	<div class="p-8 text-center text-[13px] text-[var(--color-faint)]">
		Load sebuah <code class="font-mono">uat.yml</code> untuk mulai.
	</div>
{:else}
	<div class="p-4 space-y-4">
		<div
			class="rounded-md border border-[var(--color-border)] bg-[var(--color-surface)] p-3 space-y-2"
		>
			<div class="flex items-center gap-3 flex-wrap">
				<p class="pv-eyebrow">Progress</p>
				<span class="text-[11.5px] font-mono text-[var(--color-dim)]">
					{stats.judged}/{stats.total} dinilai · {stats.pass} pass · {stats.failed} failed · {stats.skip} skip
				</span>
				<div class="ml-auto flex items-center gap-1">
					<button class="btn-mini" onclick={collapseAll} title="Tutup semua"
						>⏶ Collapse all</button
					>
					<button class="btn-mini" onclick={expandAll} title="Buka semua"
						>⏷ Expand all</button
					>
					<button
						class="btn-run ml-2"
						onclick={onRunAll}
						disabled={runningChainIdx !== null}>▶ Run all</button
					>
					<button
						class="btn-ghost"
						onclick={onResetAll}
						disabled={runningChainIdx !== null}>Reset all</button
					>
				</div>
			</div>
			<ProgressBar segments={overallSegments} />
		</div>

		{#each model.chains as chain, ci (chain.name + ':' + ci)}
			<ChainRun
				{chain}
				chainIndex={ci}
				reports={reports[ci] ?? {}}
				verdicts={verdicts[ci] ?? {}}
				chainParams={chainParams[ci] ?? {}}
				runningTestIdx={runningChainIdx === ci ? runningTestIdx : null}
				{collapseNonce}
				{expandNonce}
				onRunChain={() => onRunChain(ci)}
				onResetChain={() => onResetChain(ci)}
				onRunTest={(ti) => onRunTest(ci, ti)}
				onRunFrom={(ti) => onRunFrom(ci, ti)}
				onVerdict={(ti, v, n) => onVerdict(ci, ti, v, n)}
				onSetChainParam={(name, value) => onSetChainParam(ci, name, value)}
			/>
		{/each}
	</div>
{/if}
