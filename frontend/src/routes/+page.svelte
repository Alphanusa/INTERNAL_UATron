<script lang="ts">
  import { onMount } from 'svelte';
  import { UATService, type SessionState, type TestResult, type Verdict } from '$lib/bindings/uatron';

  type Mode = 'build' | 'run';

  let mode = $state<Mode>('build');
  let session = $state<SessionState | null>(null);
  let running = $state<Record<string, boolean>>({});
  let errorMsg = $state<string>('');

  const testCount: number = $derived(
    session?.spec?.Chains?.reduce((n: number, c) => n + c.Tests.length, 0) ?? 0
  );
  const chainCount: number = $derived(session?.spec?.Chains?.length ?? 0);
  const runCount: number = $derived(Object.keys(session?.actuals ?? {}).length);

  function shortError(e: unknown): string {
    const raw = e instanceof Error ? e.message : String(e);
    const first = raw.split('\n', 1)[0].trim();
    return first.length > 200 ? first.slice(0, 200) + '…' : first;
  }

  onMount(async () => {
    try {
      session = await UATService.LoadSample();
    } catch (e) {
      errorMsg = shortError(e);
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
      errorMsg = shortError(e);
    } finally {
      running = { ...running, [id]: false };
    }
  }

  async function runAll() {
    if (!session?.spec) return;
    for (const chain of session.spec.Chains) {
      for (const t of chain.Tests) {
        if (t.Mode !== 'http') continue;
        await runTest(t.ID);
      }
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
      errorMsg = shortError(e);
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

<div class="app">
  <!-- ================= TOPBAR ================= -->
  <header class="topbar">
    <div class="brand">
      <span class="mark" aria-hidden="true"><svg viewBox="0 0 24 24"><path d="M6 4l14 8-14 8z" /></svg></span>
      <span class="wm">UA<b>Tron</b></span>
    </div>
    <div class="modesw" role="tablist" aria-label="Mode">
      <button
        role="tab"
        aria-selected={mode === 'build'}
        class:on={mode === 'build'}
        onclick={() => (mode = 'build')}
      >
        <svg class="mi" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 3h8v8H3zM13 3h8v8h-8zM3 13h8v8H3zM13 13h8v8h-8z" /></svg>
        Build
      </button>
      <button
        role="tab"
        aria-selected={mode === 'run'}
        class:on={mode === 'run'}
        onclick={() => (mode = 'run')}
      >
        <svg class="mi" viewBox="0 0 24 24" aria-hidden="true"><path d="M6 4l14 8-14 8z" /></svg>
        Run
      </button>
    </div>
    <div class="file"><span class="dot"></span>samples/payment.yml</div>
    <div class="spacer"></div>
    <label class="env">
      env
      <select aria-label="Environment"><option>default</option></select>
    </label>
    {#if mode === 'build'}
      <div class="hint"><span class="ok"></span>YAML valid · tersimpan</div>
    {:else}
      <button class="tbtn primary" onclick={runAll}>
        <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 4l14 8-14 8z" /></svg>
        Jalankan semua
      </button>
    {/if}
  </header>

  {#if errorMsg}
    <div class="banner err">{errorMsg}</div>
  {/if}

  <!-- ================= SCREENS ================= -->
  {#if mode === 'build'}
    <div class="screen screen-build">
      <!-- editor pane placeholder for Step 2 -->
      <section class="pane editor">
        <div class="panehead dark">
          <div class="subseg" role="tablist" aria-label="Editor view">
            <button class="on" role="tab" aria-selected="true">Form</button>
            <button role="tab" aria-selected="false">Code</button>
          </div>
          <span class="plabel dim">definisi</span>
        </div>
        <div class="pane-body editor-placeholder">
          <div class="placeholder">
            <div class="placeholder-title">Editor</div>
            <div class="placeholder-desc">Form &amp; Code view masuk di Step 2.</div>
          </div>
        </div>
      </section>

      <div class="gutter gv"></div>

      <!-- preview pane -->
      <section class="pane preview">
        <div class="panehead"><span class="plabel">Pratinjau</span></div>
        <div class="pane-body preview-body">
          {#if !session}
            <div class="placeholder">
              <div class="placeholder-title">Pratinjau</div>
              <div class="placeholder-desc">Memuat definisi…</div>
            </div>
          {:else}
          <div class="pv-eyebrow">User Acceptance Test</div>
          <div class="pv-title">{session.spec?.Name ?? ''}</div>
          <div class="pv-meta">
            <span class="chip">env <b>default</b></span>
            <span class="chip">{testCount} test</span>
            <span class="chip">{chainCount} chain</span>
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
          {/if}
        </div>
      </section>
    </div>
  {:else}
    <div class="screen screen-run">
      <div class="run-left">
        <!-- main run body -->
        <section class="pane runmain">
          <div class="runtoolbar">
            <span class="runsummary"><b>{runCount}</b>/{testCount} dijalankan</span>
            <div class="spacer"></div>
            <button class="chainrun" disabled title="Export akan tersedia di slice mendatang">
              Export (redact)
            </button>
          </div>
          <div class="pane-body runbody">
            {#if !session}
              <div class="placeholder">
                <div class="placeholder-title">Sesi eksekusi</div>
                <div class="placeholder-desc">Memuat definisi…</div>
              </div>
            {:else}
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
                        {#if running[t.ID]}<span class="spin"></span>{:else}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 4l14 8-14 8z" /></svg>{/if}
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
            {/if}
          </div>
        </section>

        <div class="gutter gh"></div>

        <!-- log panel placeholder for Step 3 -->
        <section class="pane runlog">
          <div class="panehead loghead">
            <span class="plabel dim">Log</span>
            <button class="logclear" disabled>Bersihkan</button>
          </div>
          <div class="pane-body logbody">
            <div class="logempty">Log streaming masuk di Step 3.</div>
          </div>
        </section>
      </div>

      <div class="gutter gv"></div>

      <!-- vars inspector placeholder for Step 3 -->
      <aside class="pane vars">
        <div class="panehead"><span class="plabel">Variabel</span></div>
        <div class="pane-body varbody">
          <div class="placeholder">
            <div class="placeholder-title">Inspector variabel</div>
            <div class="placeholder-desc">Global, vars chain, params masuk di Step 3.</div>
          </div>
        </div>
      </aside>
    </div>
  {/if}

  <!-- ================= STATUSBAR ================= -->
  <footer class="statusbar">
    <span><b>{testCount}</b> test · <b>{runCount}</b> dijalankan</span>
    <span class="ok">goja siap</span>
    <span>.uatrun <b>cached</b></span>
    <span>goccy · sync 2-arah</span>
  </footer>
</div>

<style>
  .app {
    display: flex;
    flex-direction: column;
    height: 100vh;
  }

  /* ================= TOPBAR ================= */
  .topbar {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 0 14px;
    height: 52px;
    background: var(--ink);
    color: var(--on-dark);
    flex-shrink: 0;
    border-bottom: 1px solid var(--border);
    box-shadow: 0 1px 3px rgba(23, 32, 43, 0.04);
    z-index: 10;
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
    display: flex;
    align-items: center;
    gap: 7px;
    font-size: 12.5px;
    font-weight: 500;
    color: var(--on-dark-dim);
    padding: 6px 14px;
    border-radius: 6px;
  }
  .modesw button :global(.mi) {
    width: 13px;
    height: 13px;
    fill: currentColor;
    opacity: 0.85;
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
  .env select {
    background: transparent;
    border: none;
    color: var(--on-dark);
    font-family: 'IBM Plex Mono', monospace;
    font-weight: 500;
    font-size: 12.5px;
    cursor: pointer;
    outline: none;
  }
  .tbtn {
    display: flex;
    align-items: center;
    gap: 8px;
    font-weight: 500;
    font-size: 13px;
    padding: 8px 14px;
    border-radius: 8px;
  }
  .tbtn.primary {
    background: var(--accent);
    color: #fff;
  }
  .tbtn.primary:hover {
    background: #2f7ee6;
  }
  .tbtn.primary :global(svg) {
    width: 11px;
    height: 11px;
    fill: #fff;
    margin-left: 1px;
  }
  .hint {
    font-size: 11.5px;
    color: var(--on-dark-faint);
    font-family: 'IBM Plex Mono', monospace;
    display: flex;
    align-items: center;
    gap: 6px;
  }
  .hint .ok {
    width: 6px;
    height: 6px;
    border-radius: 50%;
    background: var(--accent);
  }

  /* ================= BANNERS ================= */
  .banner {
    padding: 8px 14px;
    font-size: 12px;
    font-family: 'IBM Plex Mono', monospace;
    flex-shrink: 0;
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
    flex: 1;
  }

  /* ================= SCREEN LAYOUTS ================= */
  .screen {
    flex: 1;
    min-height: 0;
    display: flex;
  }
  .run-left {
    flex: 1 1 auto;
    display: flex;
    flex-direction: column;
    min-width: 0;
  }
  .runmain {
    flex: 1 1 auto;
    min-height: 0;
  }
  .runlog {
    flex: 0 0 190px;
    min-height: 64px;
    background: var(--ink-2);
  }

  .gutter {
    flex-shrink: 0;
    background: var(--border);
    transition: background 0.12s;
  }
  .gutter:hover {
    background: var(--accent);
  }
  .gv {
    width: 3px;
    cursor: col-resize;
  }
  .gh {
    height: 3px;
    cursor: row-resize;
  }

  .pane {
    min-height: 0;
    overflow: hidden;
    display: flex;
    flex-direction: column;
  }
  .pane-body {
    flex: 1;
    overflow: auto;
  }
  .panehead {
    display: flex;
    align-items: center;
    gap: 10px;
    height: 40px;
    padding: 0 12px;
    flex-shrink: 0;
    border-bottom: 1px solid var(--border);
    background: var(--bg);
  }
  .panehead.dark {
    background: var(--ink);
    border-bottom: 1px solid var(--ink-line);
  }
  .panehead.dark .plabel {
    color: var(--on-dark-faint);
  }
  .panehead.loghead {
    background: var(--ink);
    border-top: 1px solid var(--border);
    border-bottom: 1px solid var(--ink-line);
  }
  .plabel {
    font-size: 10.5px;
    letter-spacing: 0.14em;
    text-transform: uppercase;
    font-weight: 600;
    color: var(--dim);
  }
  .plabel.dim {
    margin-left: auto;
  }

  .editor {
    background: var(--ink-2);
    flex: 0 0 46%;
  }
  .preview {
    background: var(--bg);
    flex: 1 1 0;
    min-width: 0;
  }
  .vars {
    background: var(--panel);
    flex: 0 0 280px;
    border-left: 1px solid var(--border);
  }

  .editor-placeholder {
    color: var(--on-dark-dim);
  }
  .placeholder {
    padding: 40px 20px;
    text-align: center;
  }
  .placeholder-title {
    font-family: 'IBM Plex Mono', monospace;
    font-size: 12px;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--faint);
    margin-bottom: 6px;
  }
  .placeholder-desc {
    font-size: 12.5px;
    color: var(--dim);
    font-style: italic;
  }

  .subseg {
    display: flex;
    background: var(--ink-2);
    border: 1px solid var(--ink-line);
    border-radius: 7px;
    padding: 2px;
    gap: 2px;
  }
  .subseg button {
    font-size: 11.5px;
    font-weight: 500;
    color: var(--on-dark-dim);
    padding: 4px 12px;
    border-radius: 5px;
    font-family: 'IBM Plex Mono', monospace;
  }
  .subseg button.on {
    background: var(--accent-bg);
    color: var(--accent-deep);
  }

  /* ================= PREVIEW ================= */
  .preview-body {
    padding: 18px 20px 50px;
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

  /* ================= RUN ================= */
  .runmain {
    background: var(--bg);
  }
  .runtoolbar {
    display: flex;
    align-items: center;
    gap: 12px;
    height: 46px;
    padding: 0 20px;
    flex-shrink: 0;
    background: var(--bg);
    border-bottom: 1px solid var(--border);
  }
  .runsummary {
    font-size: 12.5px;
    color: var(--dim);
    font-family: 'IBM Plex Mono', monospace;
  }
  .runsummary b {
    color: var(--text);
  }
  .runbody {
    padding: 18px 20px 50px;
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
  .chainrun {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 11.5px;
    font-weight: 500;
    color: var(--accent-deep);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 4px 10px;
    background: #fff;
  }
  .chainrun:hover:not(:disabled) {
    border-color: var(--accent);
    background: var(--accent-bg);
  }
  .chainrun:disabled {
    opacity: 0.4;
    cursor: not-allowed;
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

  /* ================= LOG PLACEHOLDER ================= */
  .logclear {
    margin-left: auto;
    font-size: 11px;
    color: var(--on-dark-faint);
    font-family: 'IBM Plex Mono', monospace;
    border: 1px solid var(--ink-line);
    border-radius: 5px;
    padding: 3px 9px;
    background: transparent;
  }
  .logclear:disabled {
    opacity: 0.6;
  }
  .logbody {
    padding: 8px 12px 16px;
    font-family: 'IBM Plex Mono', monospace;
    font-size: 11.5px;
    line-height: 1.7;
    color: var(--on-dark-dim);
  }
  .logempty {
    color: var(--on-dark-faint);
    font-style: italic;
  }

  /* ================= STATUSBAR ================= */
  .statusbar {
    height: 28px;
    flex-shrink: 0;
    background: var(--ink);
    border-top: 1px solid var(--border);
    display: flex;
    align-items: center;
    padding: 0 14px;
    color: var(--on-dark-faint);
    font-family: 'IBM Plex Mono', monospace;
    font-size: 11px;
  }
  .statusbar span {
    padding: 0 12px;
    border-right: 1px solid var(--ink-line);
  }
  .statusbar span:first-child {
    padding-left: 0;
  }
  .statusbar b {
    color: var(--on-dark-dim);
    font-weight: 500;
  }
  .statusbar .ok {
    color: var(--accent);
  }
</style>
