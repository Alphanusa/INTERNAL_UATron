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
		collapseNonce = 0,
		expandNonce = 0,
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
		collapseNonce?: number;
		expandNonce?: number;
		onRunChain: () => void;
		onResetChain: () => void;
		onRunTest: (ti: number) => void;
		onRunFrom: (ti: number) => void;
		onVerdict: (ti: number, value: string, note: string) => void;
		onSetChainParam: (name: string, value: unknown) => void;
	} = $props();

	let collapsed = $state<boolean>(false);
	$effect(() => {
		if (collapseNonce > 0) collapsed = true;
	});
	$effect(() => {
		if (expandNonce > 0) collapsed = false;
	});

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
		<button
			class="btn-mini"
			onclick={() => (collapsed = !collapsed)}
			title={collapsed ? 'Buka chain' : 'Tutup chain'}
			aria-label={collapsed ? 'Expand chain' : 'Collapse chain'}
		>
			{collapsed ? '▸' : '▾'}
		</button>
		<span class="pv-sn">Skenario {chainIndex + 1}</span>
		<h2 class="pv-sname">{chain.name}</h2>
		<span class="text-[10.5px] font-mono text-[var(--color-faint)]"
			>{chain.tests?.length ?? 0} test</span
		>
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

	{#if !collapsed}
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
					{collapseNonce}
					{expandNonce}
					onRun={() => onRunTest(ti)}
					onRunFrom={() => onRunFrom(ti)}
					onVerdict={(value, note) => onVerdict(ti, value, note)}
				/>
			{/each}
		</div>
	{/if}
</section>
