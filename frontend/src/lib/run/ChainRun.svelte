<script lang="ts">
	import type {
		Chain,
		TestReport,
		Verdict,
	} from '$lib/bindings/github.com/alphanusa/uatron';
	import ChainParamForm from './ChainParamForm.svelte';
	import ProgressBar from './ProgressBar.svelte';
	import TestRun from './TestRun.svelte';

	let {
		chain,
		chainIndex,
		reports,
		verdicts,
		chainParams,
		runningTestIdx,
		onRunChain,
		onResetChain,
		onRunTest,
		onRunFrom,
		onVerdict,
		onSetChainParam,
	}: {
		chain: Chain;
		chainIndex: number;
		reports: Record<number, TestReport>;
		verdicts: Record<number, Verdict>;
		chainParams: Record<string, unknown>;
		runningTestIdx: number | null;
		onRunChain: () => void;
		onResetChain: () => void;
		onRunTest: (ti: number) => void;
		onRunFrom: (ti: number) => void;
		onVerdict: (ti: number, value: string, note: string) => void;
		onSetChainParam: (name: string, value: unknown) => void;
	} = $props();

	const segments = $derived.by(() => {
		return chain.tests.map((_, ti) => {
			const v = verdicts?.[ti]?.value;
			if (v === 'pass') return 'pass' as const;
			if (v === 'failed') return 'failed' as const;
			if (v === 'skip') return 'skip' as const;
			return 'idle' as const;
		});
	});
</script>

<section class="space-y-3">
	<div class="flex items-center gap-3">
		<span class="pv-sn">Skenario {chainIndex + 1}</span>
		<h2 class="pv-sname">{chain.name}</h2>
		<div class="ml-auto flex items-center gap-2">
			<button class="btn-run" onclick={onRunChain} disabled={runningTestIdx !== null}
				>▶ Run chain</button
			>
			<button class="btn-ghost" onclick={onResetChain} disabled={runningTestIdx !== null}
				>Reset</button
			>
		</div>
	</div>

	<ProgressBar {segments} />

	{#if chain.params && Object.keys(chain.params).length}
		<ChainParamForm
			params={chain.params}
			values={chainParams ?? {}}
			setValue={onSetChainParam}
		/>
	{/if}

	<div class="space-y-2">
		{#each chain.tests as test, ti (test.id + ':' + ti)}
			<TestRun
				{test}
				testIndex={ti}
				report={reports[ti] ?? null}
				verdict={verdicts[ti] ?? null}
				running={runningTestIdx === ti}
				onRun={() => onRunTest(ti)}
				onRunFrom={() => onRunFrom(ti)}
				onVerdict={(value, note) => onVerdict(ti, value, note)}
			/>
		{/each}
	</div>
</section>
