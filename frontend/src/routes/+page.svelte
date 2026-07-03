<script lang="ts">
  import { onMount } from 'svelte';
  import { UATService, type SessionState, type TestResult, type Verdict } from '$lib/bindings/uatron';

  type Mode = 'build' | 'run';

  let mode: Mode = $state('build');
  let session: SessionState | null = $state(null);
  let running: Record<string, boolean> = $state({});
  let errorMsg: string = $state('');

  onMount(async () => {
    try {
      session = await UATService.LoadSample();
    } catch (e) {
      errorMsg = String(e);
    }
  });

  async function runTest(id: string) {
    if (running[id]) return;
    running = { ...running, [id]: true };
    try {
      const res = await UATService.RunTest(id);
      if (res && session) {
        session.actuals = { ...session.actuals, [id]: res };
      }
    } catch (e) {
      errorMsg = String(e);
    } finally {
      running = { ...running, [id]: false };
    }
  }

  async function setVerdict(id: string, value: string) {
    const current = session?.verdicts[id]?.value ?? '';
    const next = current === value ? '' : value;
    try {
      const v = await UATService.SetVerdict(id, next, session?.verdicts[id]?.note ?? '');
      if (!session) return;
      const map = { ...session.verdicts };
      if (next === '') delete map[id];
      else if (v) map[id] = v;
      session.verdicts = map;
    } catch (e) {
      errorMsg = String(e);
    }
  }

  function summary(a: TestResult | undefined): string {
    if (!a) return 'Belum dijalankan';
    if (!a.http) return '—';
    if (a.http.error) return `error: ${a.http.error}`;
    return `${a.http.status} · ${a.http.duration_ms}ms`;
  }

  function verdictLabel(v: Verdict | undefined): string {
    return v?.value ?? '';
  }
</script>

<header class="topbar">
  <div class="brand">
    <span class="mark"><svg viewBox="0 0 24 24"><path d="M6 4l14 8-14 8z" /></svg></span>
    <span class="wm">UA<b>Tron</b></span>
  </div>
  <div class="modesw">
    <button class:on={mode === 'build'} onclick={() => (mode = 'build')}>Build</button>
    <button class:on={mode === 'run'} onclick={() => (mode = 'run')}>Run</button>
  </div>
  <div class="file"><span class="dot"></span>samples/payment.yml</div>
  <div class="spacer"></div>
  <div class="env"><span>env</span><b>default</b></div>
</header>

{#if errorMsg}
  <div class="banner err">{errorMsg}</div>
{/if}

{#if !session}
  <div class="loading">Memuat definisi…</div>
{:else if mode === 'build'}
  <main class="body">
    <div class="pv-eyebrow">User Acceptance Test</div>
    <div class="pv-title">{session.spec?.Name ?? ''}</div>
    <div class="pv-meta">
      <span class="chip">env <b>default</b></span>
      <span class="chip">{session.spec?.Chains?.reduce((n: number, c) => n + c.Tests.length, 0) ?? 0} test</span>
      <span class="chip">{session.spec?.Chains?.length ?? 0} chain</span>
    </div>
    {#each session.spec?.Chains ?? [] as chain, ci}
      <div class="pv-scenario">
        <div class="pv-scenario-h">
          <span class="pv-sn">Skenario {ci + 1}</span>
          <span class="pv-sname">{chain.Name}</span>
          <span class="rule"></span>
        </div>
        {#each chain.Tests as t}
          <div class="pv-tc">
            <div class="pv-tc-h">
              <span class="pv-id">{t.ID}</span>
              <span class="mode {t.Mode}">{t.Mode}</span>
              <span class="pv-name">{t.Name}</span>
              <span class="pv-mod">{t.Module}</span>
            </div>
            <div class="pv-desc">{t.Description}</div>
            {#if t.Steps?.length}
              <div class="pv-line"><span class="k">Langkah</span><span>{t.Steps.join(' · ')}</span></div>
            {/if}
            {#if t.Expected}
              <div class="pv-line"><span class="k">Diharapkan</span><span>{t.Expected}</span></div>
            {/if}
          </div>
        {/each}
      </div>
    {/each}
  </main>
{:else}
  <main class="body">
    <div class="pv-eyebrow">Sesi eksekusi</div>
    <div class="pv-title">{session.spec?.Name ?? ''}</div>
    {#each session.spec?.Chains ?? [] as chain, ci}
      <div class="pv-scenario">
        <div class="pv-scenario-h">
          <span class="pv-sn">Skenario {ci + 1}</span>
          <span class="pv-sname">{chain.Name}</span>
          <span class="rule"></span>
        </div>
        {#each chain.Tests as t}
          {@const actual = session.actuals[t.ID]}
          {@const verdict = session.verdicts[t.ID]}
          <div class="rc v-{verdictLabel(verdict)}">
            <div class="rc-h">
              <span class="pv-id">{t.ID}</span>
              <span class="mode {t.Mode}">{t.Mode}</span>
              <span class="pv-name">{t.Name}</span>
              <span class="pv-mod">{t.Module}</span>
              <button
                class="runbtn"
                disabled={running[t.ID] || t.Mode !== 'http'}
                title={t.Mode !== 'http' ? 'command mode belum didukung di slice ini' : 'Jalankan'}
                onclick={() => runTest(t.ID)}
              >
                {#if running[t.ID]}<span class="spin"></span>{:else}<svg viewBox="0 0 24 24"><path d="M6 4l14 8-14 8z" /></svg>{/if}
              </button>
            </div>
            <div class="rc-body">
              <div class="pv-desc">{t.Description}</div>
              {#if t.Expected}
                <div class="pv-line"><span class="k">Diharapkan</span><span>{t.Expected}</span></div>
              {/if}
              <div class="actual">
                <span class="k">Hasil aktual</span>
                <span class="av" class:done={!!actual} class:running={running[t.ID]}>{summary(actual)}</span>
              </div>
              {#if actual?.http?.body}
                <details class="body-detail"><summary>Response body</summary><pre>{actual.http.body}</pre></details>
              {/if}
              <div class="verdict">
                <div class="vbtns">
                  <button class="vbtn vp" class:on={verdict?.value === 'pass'} onclick={() => setVerdict(t.ID, 'pass')}>Pass</button>
                  <button class="vbtn vf" class:on={verdict?.value === 'failed'} onclick={() => setVerdict(t.ID, 'failed')}>Failed</button>
                  <button class="vbtn vs" class:on={verdict?.value === 'skip'} onclick={() => setVerdict(t.ID, 'skip')}>Skip</button>
                </div>
              </div>
            </div>
          </div>
        {/each}
      </div>
    {/each}
  </main>
{/if}

<style>
  :global(.topbar) {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 0 14px;
    height: 52px;
    background: var(--ink);
    color: var(--on-dark);
    border-bottom: 1px solid var(--border);
    box-shadow: 0 1px 3px rgba(23, 32, 43, 0.04);
  }
  .brand {
    display: flex;
    align-items: center;
    gap: 9px;
  }
  .mark {
    width: 22px;
    height: 22px;
    border-radius: 6px;
    background: var(--accent);
    display: grid;
    place-items: center;
    box-shadow: inset 0 0 0 1px rgba(255, 255, 255, 0.12);
  }
  .mark :global(svg) {
    width: 11px;
    height: 11px;
    fill: #fff;
    margin-left: 1px;
  }
  .wm {
    font-family: 'IBM Plex Mono', monospace;
    font-weight: 600;
    font-size: 16px;
    letter-spacing: 0.02em;
  }
  .wm :global(b) {
    color: var(--accent);
  }
  .modesw {
    display: flex;
    background: var(--ink-2);
    border: 1px solid var(--ink-line);
    border-radius: 9px;
    padding: 3px;
    gap: 3px;
    margin-left: 6px;
  }
  .modesw button {
    font-size: 12.5px;
    font-weight: 500;
    color: var(--on-dark-dim);
    padding: 6px 14px;
    border-radius: 6px;
  }
  .modesw button.on {
    background: var(--accent);
    color: #fff;
  }
  .file {
    display: flex;
    align-items: center;
    gap: 7px;
    font-family: 'IBM Plex Mono', monospace;
    font-size: 12.5px;
    color: var(--on-dark-dim);
    padding-left: 16px;
    border-left: 1px solid var(--ink-line);
  }
  .dot {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--on-dark-faint);
  }
  .spacer {
    flex: 1;
  }
  .env {
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 12.5px;
    color: var(--on-dark-dim);
    background: var(--ink-2);
    border: 1px solid var(--ink-line);
    padding: 5px 11px;
    border-radius: 7px;
    font-family: 'IBM Plex Mono', monospace;
  }
  .env b {
    color: var(--on-dark);
    font-weight: 500;
  }

  .banner {
    padding: 8px 14px;
    font-size: 12px;
    font-family: 'IBM Plex Mono', monospace;
  }
  .banner.err {
    background: var(--fail-bg);
    color: var(--fail);
    border-bottom: 1px solid var(--fail);
  }
  .loading {
    padding: 40px;
    color: var(--dim);
    font-style: italic;
  }

  .body {
    overflow: auto;
    padding: 18px 20px 50px;
    height: calc(100vh - 52px);
  }
  .pv-eyebrow {
    font-size: 10.5px;
    letter-spacing: 0.16em;
    text-transform: uppercase;
    color: var(--accent);
    font-weight: 600;
  }
  .pv-title {
    font-size: 22px;
    font-weight: 600;
    margin: 4px 0 10px;
    letter-spacing: -0.01em;
  }
  .pv-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
  }
  .chip {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    font-size: 11.5px;
    font-family: 'IBM Plex Mono', monospace;
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 4px 9px;
    color: var(--dim);
  }
  .chip b {
    color: var(--text);
    font-weight: 500;
  }

  .pv-scenario {
    margin-top: 22px;
  }
  .pv-scenario-h {
    display: flex;
    align-items: center;
    gap: 10px;
    margin-bottom: 10px;
  }
  .pv-sn {
    font-size: 10px;
    letter-spacing: 0.14em;
    text-transform: uppercase;
    color: var(--faint);
    font-weight: 600;
  }
  .pv-sname {
    font-weight: 600;
    font-size: 14.5px;
  }
  .rule {
    flex: 1;
    height: 1px;
    background: var(--border);
  }

  .pv-tc,
  .rc {
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--surf);
    padding: 12px 14px;
    margin-bottom: 9px;
    box-shadow: 0 1px 2px rgba(23, 32, 43, 0.05);
  }
  .rc {
    padding: 0;
    overflow: hidden;
  }
  .rc.v-pass {
    border-left: 3px solid var(--pass);
  }
  .rc.v-failed {
    border-left: 3px solid var(--fail);
  }
  .rc.v-skip {
    border-left: 3px solid var(--idle);
  }
  .pv-tc-h,
  .rc-h {
    display: flex;
    align-items: center;
    gap: 9px;
  }
  .rc-h {
    padding: 11px 14px;
    border-bottom: 1px solid var(--border-2);
  }
  .pv-tc-h {
    margin-bottom: 6px;
  }
  .pv-id {
    font-family: 'IBM Plex Mono', monospace;
    font-weight: 600;
    font-size: 12.5px;
  }
  .pv-name {
    font-weight: 500;
    font-size: 13.5px;
  }
  .pv-mod {
    margin-left: auto;
    font-size: 11px;
    color: var(--faint);
    font-family: 'IBM Plex Mono', monospace;
  }
  .rc-h .pv-mod {
    margin-left: auto;
  }
  .pv-desc {
    font-size: 12.5px;
    color: var(--dim);
    margin-bottom: 6px;
  }
  .pv-line {
    font-size: 12px;
    color: var(--dim);
    display: grid;
    grid-template-columns: 90px 1fr;
    gap: 10px;
    margin-top: 3px;
  }
  .pv-line .k {
    font-size: 9.5px;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
    padding-top: 2px;
  }

  .mode {
    font-family: 'IBM Plex Mono', monospace;
    font-size: 9.5px;
    letter-spacing: 0.05em;
    text-transform: uppercase;
    padding: 2px 6px;
    border-radius: 4px;
    font-weight: 500;
  }
  .mode.http {
    background: var(--http-bg);
    color: var(--http);
  }
  .mode.command {
    background: var(--cmd-bg);
    color: var(--cmd);
  }

  .rc-body {
    padding: 11px 14px 13px;
    font-size: 12.5px;
  }
  .runbtn {
    width: 28px;
    height: 28px;
    border-radius: 7px;
    border: 1px solid var(--border);
    display: grid;
    place-items: center;
    background: #fff;
    transition: 0.15s;
    margin-left: 6px;
  }
  .runbtn:hover:not(:disabled) {
    border-color: var(--accent);
    background: var(--accent-bg);
  }
  .runbtn:disabled {
    opacity: 0.4;
    cursor: not-allowed;
  }
  .runbtn :global(svg) {
    width: 9px;
    height: 9px;
    fill: var(--accent-deep);
    margin-left: 1px;
  }
  .spin {
    display: inline-block;
    width: 10px;
    height: 10px;
    border: 1.5px solid var(--run);
    border-top-color: transparent;
    border-radius: 50%;
    animation: sp 0.7s linear infinite;
  }
  @keyframes sp {
    to {
      transform: rotate(360deg);
    }
  }

  .actual {
    margin-top: 10px;
    border-top: 1px dashed var(--border);
    padding-top: 9px;
    display: grid;
    grid-template-columns: 90px 1fr;
    gap: 10px;
  }
  .actual .k {
    font-size: 9.5px;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--faint);
  }
  .av {
    font-family: 'IBM Plex Mono', monospace;
    font-size: 12px;
    color: var(--faint);
  }
  .av.done {
    color: var(--text);
  }
  .av.running {
    color: var(--run);
  }

  .body-detail {
    margin-top: 8px;
    font-family: 'IBM Plex Mono', monospace;
    font-size: 11px;
  }
  .body-detail summary {
    cursor: pointer;
    color: var(--dim);
    font-size: 11px;
  }
  .body-detail pre {
    background: var(--panel);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 8px 10px;
    margin-top: 6px;
    max-height: 240px;
    overflow: auto;
    white-space: pre-wrap;
    word-break: break-all;
  }

  .verdict {
    margin-top: 11px;
    border-top: 1px dashed var(--border);
    padding-top: 10px;
    display: flex;
    gap: 10px;
    align-items: center;
    flex-wrap: wrap;
  }
  .vbtns {
    display: flex;
    gap: 6px;
  }
  .vbtn {
    font-size: 11.5px;
    font-weight: 500;
    border: 1px solid var(--border);
    border-radius: 7px;
    padding: 5px 13px;
    background: #fff;
    color: var(--dim);
  }
  .vbtn:hover {
    border-color: var(--dim);
  }
  .vbtn.vp.on {
    background: var(--pass-bg);
    border-color: var(--pass);
    color: var(--pass);
  }
  .vbtn.vf.on {
    background: var(--fail-bg);
    border-color: var(--fail);
    color: var(--fail);
  }
  .vbtn.vs.on {
    background: var(--idle-bg);
    border-color: var(--idle);
    color: var(--idle);
  }
</style>
