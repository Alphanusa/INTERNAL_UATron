<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { UATService, type SessionState, type TestResult, type Verdict } from '$lib/bindings/uatron';
  import type { Test } from '$lib/bindings/uatron/internal/uatspec/models';

  type Mode = 'build' | 'run';
  type EditorView = 'form' | 'code';
  type LogLine = { at: string; html: string; cls?: string };

  let mode = $state<Mode>('build');
  let editorView = $state<EditorView>('form');
  let session = $state<SessionState | null>(null);
  // Wails class-instance bindings aren't wrapped by Svelte's $state proxy
  // (only plain objects/arrays are). Keep the mutable maps at top level so
  // reactivity fires on assignment.
  let actuals = $state<{ [k: string]: TestResult | undefined }>({});
  let verdicts = $state<{ [k: string]: Verdict | undefined }>({});
  let selected = $state<{ ci: number; ti: number }>({ ci: 0, ti: 0 });
  let rawYAML = $state<string>('');
  let running = $state<Record<string, boolean>>({});
  let errorMsg = $state<string>('');

  // Run screen state (Step 3)
  let logLines = $state<LogLine[]>([]);
  let logBody: HTMLDivElement | null = $state(null);
  let activeChain = $state<string>('—');
  // Chain params values, indexed by chain name → param name → current value.
  // Local only; env cache persistence lands with the environment slice.
  let chainParams = $state<Record<string, Record<string, any>>>({});
  // Which sensitive rows are currently revealed. Global rows keyed by
  // "global.<k>", chain vars by "vars.<chainName>.<k>".
  let revealed = $state<Record<string, boolean>>({});

  // Reactive "vars chain" — currently populated by parsing PostScript hints
  // from each test that has run in this session (goja executor is a later
  // slice; this gives the inspector real content in the meantime).
  const liveVars = $derived.by<Record<string, string>>(() => {
    const out: Record<string, string> = {};
    if (!session?.spec?.Chains) return out;
    for (const chain of session.spec.Chains) {
      if (chain.Name !== activeChain) continue;
      for (const t of chain.Tests) {
        if (!actuals[t.ID]) continue;
        // Parse "vars.foo = ..." from PostScript so the inspector can hint
        // at what will land there once goja is wired.
        const post = t.PostScript ?? '';
        const re = /vars\.([A-Za-z_][A-Za-z0-9_]*)\s*=/g;
        let m: RegExpExecArray | null;
        while ((m = re.exec(post)) !== null) {
          out[m[1]] = '⟨akan diisi post_script⟩';
        }
      }
    }
    return out;
  });

  const testCount: number = $derived(
    session?.spec?.Chains?.reduce((n: number, c) => n + c.Tests.length, 0) ?? 0
  );
  const chainCount: number = $derived(session?.spec?.Chains?.length ?? 0);
  const runCount: number = $derived(Object.keys(actuals).length);

  const allTests: Array<{ ci: number; ti: number; test: Test }> = $derived.by(() => {
    const out: Array<{ ci: number; ti: number; test: Test }> = [];
    if (!session?.spec?.Chains) return out;
    session.spec.Chains.forEach((c, ci) => c.Tests.forEach((t, ti) => out.push({ ci, ti, test: t })));
    return out;
  });

  const currentTest: Test | null = $derived(
    session?.spec?.Chains?.[selected.ci]?.Tests?.[selected.ti] ?? null
  );

  const highlightedYAML: string[] = $derived(rawYAML.split('\n').map(hlLine));

  function selectTest(ci: number, ti: number) {
    selected = { ci, ti };
  }

  function onSelectChange(e: Event) {
    const value = (e.target as HTMLSelectElement).value;
    const [ci, ti] = value.split('.').map(Number);
    selectTest(ci, ti);
  }

  function shortError(e: unknown): string {
    const raw = e instanceof Error ? e.message : String(e);
    const first = raw.split('\n', 1)[0].trim();
    return first.length > 200 ? first.slice(0, 200) + '…' : first;
  }

  onMount(async () => {
    try {
      const s = await UATService.LoadSample();
      session = s;
      // Flatten the class-instance maps to plain objects so Svelte's proxy
      // tracks subsequent mutations.
      actuals = s?.actuals ? { ...s.actuals } : {};
      verdicts = s?.verdicts ? { ...s.verdicts } : {};
      rawYAML = (await UATService.RawYAML()) ?? '';
    } catch (e) {
      errorMsg = shortError(e);
    }
  });

  /* ---- YAML highlight (adapted from docs/prototype/uatron.html) ---- */
  function escHTML(s: string): string {
    return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;');
  }
  function hlVal(v: string): string {
    let s = escHTML(v);
    s = s
      .replace(/\$\{[^}]+\}/g, (x) => '' + x + '')
      .replace(/"[^"]*"/g, (x) => '' + x + '')
      .replace(/\b(true|false|\d+[a-z]?)\b/g, (x) => '' + x + '');
    return s
      .replace(/([^]*)/g, '<span class="cv">$1</span>')
      .replace(/([^]*)/g, '<span class="cs">$1</span>')
      .replace(/([^]*)/g, '<span class="cn">$1</span>');
  }
  function hlLine(line: string): string {
    if (/^\s*#/.test(line)) return '<span class="cc">' + escHTML(line) + '</span>';
    const m = line.match(/^(\s*)(- )?(.*)$/);
    const ind = m?.[1] ?? '';
    const dash = m?.[2] ? '<span class="cp">- </span>' : '';
    const rest = m?.[3] ?? '';
    if (rest === '') return ind + dash;
    const kv = rest.match(/^([^:#]+):(.*)$/);
    if (kv)
      return (
        ind +
        dash +
        '<span class="ck">' +
        escHTML(kv[1]) +
        '</span><span class="cp">:</span>' +
        (kv[2] === '' ? '' : hlVal(kv[2]))
      );
    return ind + dash + '<span class="src">' + hlVal(rest) + '</span>';
  }

  function ts(): string {
    return new Date().toLocaleTimeString('id-ID', { hour12: false });
  }
  function log(html: string, cls?: string) {
    logLines = [...logLines, { at: ts(), html, cls }];
    // Scroll log body to the newest line on the next tick.
    tick().then(() => {
      if (logBody) logBody.scrollTop = logBody.scrollHeight;
    });
  }
  function clearLog() {
    logLines = [];
  }

  function findTest(id: string): { chain: string; test: Test } | null {
    if (!session?.spec?.Chains) return null;
    for (const chain of session.spec.Chains) {
      for (const t of chain.Tests) {
        if (t.ID === id) return { chain: chain.Name, test: t };
      }
    }
    return null;
  }

  async function runTest(id: string) {
    if (running[id]) return;
    const found = findTest(id);
    if (found) activeChain = found.chain;
    running = { ...running, [id]: true };
    log(`<b>${id}</b> ▷ mulai · ${found?.test.Mode ?? '?'}`);
    if (found?.test.Mode === 'http' && found.test.HTTP) {
      log(`→ ${found.test.HTTP.Method} ${found.test.HTTP.URL}`, 'dim');
    } else if (found?.test.Mode === 'command' && found.test.Command) {
      log(`$ ${found.test.Command.Exec} ${(found.test.Command.Args ?? []).join(' ')}`, 'dim');
    }
    try {
      const res = await UATService.RunTest(id);
      if (res) {
        actuals = { ...actuals, [id]: res };
      }
      if (res?.http) {
        if (res.http.error) log(`← error · ${res.http.error}`, 'dim');
        else log(`← ${res.http.status} · ${res.http.duration_ms}ms`, 'dim');
      }
      // Reveal PostScript-hinted vars in the accent stream.
      const post = found?.test.PostScript ?? '';
      const re = /vars\.([A-Za-z_][A-Za-z0-9_]*)\s*=/g;
      let m: RegExpExecArray | null;
      while ((m = re.exec(post)) !== null) {
        log(`post_script → vars.${m[1]}`, 'accent');
      }
      log(`<b>${id}</b> selesai · nunggu verdict`);
    } catch (e) {
      const msg = shortError(e);
      log(`<b>${id}</b> gagal · ${msg}`, 'dim');
      errorMsg = msg;
    } finally {
      running = { ...running, [id]: false };
    }
  }

  async function runAll() {
    if (!session?.spec) return;
    log('── jalankan semua ──');
    for (const chain of session.spec.Chains) {
      for (const t of chain.Tests) {
        if (t.Mode !== 'http') continue;
        await runTest(t.ID);
      }
    }
  }

  async function runChain(ci: number) {
    if (!session?.spec) return;
    const chain = session.spec.Chains[ci];
    if (!chain) return;
    activeChain = chain.Name;
    log(`── jalankan chain "${chain.Name}" ──`);
    for (const t of chain.Tests) {
      if (t.Mode !== 'http') continue;
      await runTest(t.ID);
    }
  }

  function paramValue(chain: string, key: string, fallback: any): any {
    return chainParams[chain]?.[key] ?? fallback;
  }
  function setParam(chain: string, key: string, value: any) {
    const prev = chainParams[chain] ?? {};
    chainParams = { ...chainParams, [chain]: { ...prev, [key]: value } };
  }
  function toggleReveal(key: string) {
    revealed = { ...revealed, [key]: !revealed[key] };
  }

  async function setVerdict(id: string, value: string) {
    const current = verdicts[id]?.value ?? '';
    const next = current === value ? '' : value;
    try {
      const v = await UATService.SetVerdict(id, next, verdicts[id]?.note ?? '');
      const map = { ...verdicts };
      if (next === '') delete map[id];
      else if (v) map[id] = v;
      verdicts = map;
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
      <!-- editor pane -->
      <section class="pane editor">
        <div class="panehead dark">
          <div class="subseg" role="tablist" aria-label="Editor view">
            <button
              class:on={editorView === 'form'}
              role="tab"
              aria-selected={editorView === 'form'}
              onclick={() => (editorView = 'form')}>Form</button>
            <button
              class:on={editorView === 'code'}
              role="tab"
              aria-selected={editorView === 'code'}
              onclick={() => (editorView = 'code')}>Code</button>
          </div>
          <span class="plabel dim">definisi</span>
        </div>

        {#if editorView === 'form'}
          <div class="pane-body form">
            {#if !currentTest}
              <div class="placeholder">
                <div class="placeholder-title">Editor</div>
                <div class="placeholder-desc">Memuat definisi…</div>
              </div>
            {:else}
              {@const t = currentTest}
              <div class="formsel">
                <select
                  value={`${selected.ci}.${selected.ti}`}
                  onchange={onSelectChange}
                  aria-label="Pilih test">
                  {#each allTests as { ci, ti, test }}
                    <option value={`${ci}.${ti}`}>{test.ID} · {test.Name}</option>
                  {/each}
                </select>
              </div>

              <div class="fsec">
                <div class="fsec-h">Umum</div>
                <div class="frow">
                  <label for="f-id">ID</label>
                  <input id="f-id" class="finput" value={t.ID} readonly />
                </div>
                <div class="frow">
                  <label for="f-name">Nama</label>
                  <input id="f-name" class="finput" value={t.Name} readonly />
                </div>
                <div class="frow">
                  <label for="f-module">Modul</label>
                  <input id="f-module" class="finput" value={t.Module} readonly />
                </div>
                <div class="frow">
                  <label for="f-desc">Deskripsi</label>
                  <textarea id="f-desc" class="finput" readonly>{t.Description}</textarea>
                </div>
              </div>

              <div class="fsec">
                <div class="fsec-h">Mode eksekusi</div>
                <div class="modetoggle">
                  <button class:on={t.Mode === 'http'} class:http={t.Mode === 'http'} disabled title="Ganti mode: sync AST goccy masuk di slice mendatang">HTTP</button>
                  <button class:on={t.Mode === 'command'} class:command={t.Mode === 'command'} disabled title="Ganti mode: sync AST goccy masuk di slice mendatang">Command</button>
                </div>
              </div>

              {#if t.Mode === 'http' && t.HTTP}
                <div class="fsec">
                  <div class="fsec-h">Request<span class="mode http">http</span></div>
                  <div class="frow">
                    <label for="f-method">Method</label>
                    <input id="f-method" class="finput" value={t.HTTP.Method} readonly />
                  </div>
                  <div class="frow">
                    <label for="f-url">URL</label>
                    <input id="f-url" class="finput" value={t.HTTP.URL} readonly />
                  </div>
                  <div class="frow">
                    <div class="flabel">Headers</div>
                    {#each Object.entries(t.HTTP.Headers ?? {}) as [k, v]}
                      <div class="kvrow">
                        <input class="finput" value={k} readonly />
                        <input class="finput" value={v} readonly />
                      </div>
                    {/each}
                    {#if Object.keys(t.HTTP.Headers ?? {}).length === 0}
                      <div class="fnone">Belum ada header.</div>
                    {/if}
                    <button class="addrow" disabled title="Sync AST goccy masuk di slice mendatang"><span>+</span> Tambah header</button>
                  </div>
                </div>
              {:else if t.Mode === 'command' && t.Command}
                <div class="fsec">
                  <div class="fsec-h">Command<span class="mode command">command</span></div>
                  <div class="frow">
                    <label for="f-exec">Executable</label>
                    <input id="f-exec" class="finput" value={t.Command.Exec} readonly />
                  </div>
                  <div class="frow">
                    <div class="flabel">Arguments</div>
                    {#each t.Command.Args ?? [] as arg}
                      <div class="kvrow">
                        <input class="finput" value={arg} readonly />
                      </div>
                    {/each}
                    {#if (t.Command.Args ?? []).length === 0}
                      <div class="fnone">Belum ada argument.</div>
                    {/if}
                    <button class="addrow" disabled title="Sync AST goccy masuk di slice mendatang"><span>+</span> Tambah argument</button>
                  </div>
                  <div class="frow">
                    <label for="f-cwd">Working dir</label>
                    <input id="f-cwd" class="finput" value={t.Command.Cwd} readonly />
                  </div>
                  <div class="frow">
                    <div class="flabel">Env</div>
                    {#each Object.entries(t.Command.Env ?? {}) as [k, v]}
                      <div class="kvrow">
                        <input class="finput" value={k} readonly />
                        <input class="finput" value={v} readonly />
                      </div>
                    {/each}
                    {#if Object.keys(t.Command.Env ?? {}).length === 0}
                      <div class="fnone">Belum ada env.</div>
                    {/if}
                    <button class="addrow" disabled title="Sync AST goccy masuk di slice mendatang"><span>+</span> Tambah env</button>
                  </div>
                </div>
              {/if}

              <div class="fsec">
                <div class="fsec-h">Parameter</div>
                {#each Object.entries(t.Params ?? {}) as [k, decl]}
                  <div class="kvrow">
                    <input class="finput" value={k} readonly />
                    <input class="finput ftype" value={decl?.Type ?? 'text'} readonly />
                    <input class="finput" value={String(decl?.Default ?? '')} readonly />
                  </div>
                {/each}
                {#if Object.keys(t.Params ?? {}).length === 0}
                  <div class="fnone">Belum ada parameter.</div>
                {/if}
                <button class="addrow" disabled title="Sync AST goccy masuk di slice mendatang"><span>+</span> Tambah parameter</button>
              </div>

              <div class="fsec">
                <div class="fsec-h">post_script · goja</div>
                <textarea class="finput mono" placeholder="// JavaScript" readonly>{t.PostScript ?? ''}</textarea>
              </div>
            {/if}
          </div>
        {:else}
          <div class="pane-body code">
            {#if !rawYAML}
              <div class="placeholder">
                <div class="placeholder-title">Code</div>
                <div class="placeholder-desc">Memuat YAML…</div>
              </div>
            {:else}
              {#each highlightedYAML as line, i}
                <div class="ln"><span class="lnum">{i + 1}</span><span class="src">{@html line}</span></div>
              {/each}
            {/if}
          </div>
        {/if}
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
              {#each chain.Tests as t, ti}
                <button
                  type="button"
                  class="pv-tc"
                  class:sel={selected.ci === ci && selected.ti === ti}
                  onclick={() => selectTest(ci, ti)}
                  title="Klik untuk pilih test ini di editor">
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
                </button>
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
                  <button class="chainrun" onclick={() => runChain(ci)}>
                    <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 4l14 8-14 8z" /></svg>
                    Jalankan chain
                  </button>
                </div>

                {#if Object.keys(chain.Params ?? {}).length > 0}
                  <div class="cparams">
                    <div class="cparams-h">
                      Parameter chain<span class="lockp">diisi sebelum run</span>
                    </div>
                    <div class="cpgrid">
                      {#each Object.entries(chain.Params ?? {}) as [k, decl]}
                        {@const pkey = `${chain.Name}.${k}`}
                        {@const cur = paramValue(chain.Name, k, decl?.Default ?? '')}
                        <div class="cpfield">
                          <label for={`cp-${ci}-${k}`}>
                            {k}{#if decl?.Required}<span class="req">*</span>{/if}
                            <span class="cptype">{decl?.Type ?? 'text'}</span>
                          </label>
                          {#if decl?.Type === 'select'}
                            <select
                              id={`cp-${ci}-${k}`}
                              class="cpin"
                              value={String(cur)}
                              onchange={(e) => setParam(chain.Name, k, (e.target as HTMLSelectElement).value)}>
                              {#each decl.Options ?? [] as o}
                                <option value={o}>{o}</option>
                              {/each}
                            </select>
                          {:else if decl?.Type === 'boolean'}
                            <div class="boolrow">
                              <button
                                class="toggle"
                                class:on={!!cur}
                                aria-pressed={!!cur}
                                onclick={() => setParam(chain.Name, k, !cur)}
                                aria-label={`Toggle ${k}`}></button>
                              <span>{cur ? 'aktif' : 'nonaktif'}</span>
                            </div>
                          {:else if decl?.Type === 'password'}
                            <div class="pwwrap">
                              <input
                                id={`cp-${ci}-${k}`}
                                class="cpin"
                                type={revealed[pkey] ? 'text' : 'password'}
                                value={String(cur ?? '')}
                                oninput={(e) => setParam(chain.Name, k, (e.target as HTMLInputElement).value)} />
                              <button class="pwtoggle" onclick={() => toggleReveal(pkey)}>
                                {revealed[pkey] ? 'tutup' : 'lihat'}
                              </button>
                            </div>
                          {:else}
                            <input
                              id={`cp-${ci}-${k}`}
                              class="cpin"
                              type="text"
                              inputmode={decl?.Type === 'number' ? 'numeric' : undefined}
                              value={String(cur ?? '')}
                              oninput={(e) => setParam(chain.Name, k, (e.target as HTMLInputElement).value)} />
                          {/if}
                          {#if decl?.Description}
                            <div class="cpdesc">{decl.Description}</div>
                          {/if}
                        </div>
                      {/each}
                    </div>
                  </div>
                {/if}

                {#each chain.Tests as t}
                  {@const actual = actuals[t.ID]}
                  {@const verdict = verdicts[t.ID]}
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

        <!-- log panel -->
        <section class="pane runlog">
          <div class="panehead loghead">
            <span class="plabel dim">Log</span>
            <button class="logclear" onclick={clearLog}>Bersihkan</button>
          </div>
          <div class="pane-body logbody" bind:this={logBody}>
            {#if logLines.length === 0}
              <div class="logempty">Belum ada aktivitas. Jalankan test untuk melihat log.</div>
            {:else}
              {#each logLines as line}
                <div class="logline {line.cls ?? ''}">
                  <span class="lt">{line.at}</span>{@html line.html}
                </div>
              {/each}
            {/if}
          </div>
        </section>
      </div>

      <div class="gutter gv"></div>

      <!-- vars inspector -->
      <aside class="pane vars">
        <div class="panehead"><span class="plabel">Variabel</span></div>
        <div class="pane-body varbody">
          <!-- global -->
          <div class="vgroup">
            <div class="vgroup-h">
              global<span class="scope lock">terkunci</span>
            </div>
            {#if session?.spec?.Config?.Global && Object.keys(session.spec.Config.Global).length > 0}
              {#each Object.entries(session.spec.Config.Global) as [k, decl]}
                {@const gkey = `global.${k}`}
                {@const shown = decl?.Sensitive && !revealed[gkey] ? '••••••••' : String(decl?.Default ?? '')}
                <div class="vrow">
                  <span class="vkey">{k}</span>
                  <div style="flex:1">
                    <div class="vval locked">{shown}</div>
                    {#if decl?.Description}
                      <div class="vdesc">{decl.Description}</div>
                    {/if}
                  </div>
                  {#if decl?.Sensitive}
                    <button class="reveal" onclick={() => toggleReveal(gkey)}>
                      {revealed[gkey] ? 'tutup' : 'lihat'}
                    </button>
                  {/if}
                </div>
              {/each}
            {:else}
              <div class="vempty">Belum ada global.</div>
            {/if}
          </div>

          <!-- vars chain -->
          <div class="vgroup">
            <div class="vgroup-h">
              vars chain<span class="scope">{activeChain}</span>
            </div>
            {#if Object.keys(liveVars).length === 0}
              <div class="vempty">Muncul saat test dijalankan.</div>
            {:else}
              {#each Object.entries(liveVars) as [k, v]}
                <div class="vrow">
                  <span class="vkey">{k}</span>
                  <div style="flex:1"><div class="vval">{v}</div></div>
                </div>
              {/each}
            {/if}
          </div>

          <!-- params (of active chain) -->
          {#if session?.spec?.Chains}
            {@const active = session.spec.Chains.find((c) => c.Name === activeChain)}
            {#if active && Object.keys(active.Params ?? {}).length > 0}
              <div class="vgroup">
                <div class="vgroup-h">
                  params<span class="scope">{active.Name}</span>
                </div>
                {#each Object.entries(active.Params ?? {}) as [k, decl]}
                  {@const cur = paramValue(active.Name, k, decl?.Default ?? '')}
                  <div class="vrow">
                    <span class="vkey">{k}</span>
                    <div style="flex:1"><div class="vval">{String(cur ?? '')}</div></div>
                  </div>
                {/each}
              </div>
            {/if}
          {/if}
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

  /* ================= EDITOR: FORM ================= */
  .form {
    padding: 14px 16px 40px;
    color: var(--on-dark);
  }
  .formsel {
    display: flex;
    align-items: center;
    gap: 8px;
    margin-bottom: 16px;
  }
  .formsel select {
    background: var(--ink);
    border: 1px solid var(--ink-line);
    color: var(--on-dark);
    border-radius: 7px;
    padding: 7px 10px;
    font-family: 'IBM Plex Mono', monospace;
    font-size: 12.5px;
    width: 100%;
  }
  .fsec {
    border: 1px solid var(--ink-line);
    border-radius: 10px;
    padding: 13px 14px;
    margin-bottom: 12px;
    background: var(--ink);
  }
  .fsec-h {
    font-size: 10px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    color: var(--on-dark-faint);
    font-weight: 600;
    margin-bottom: 11px;
    display: flex;
    align-items: center;
    gap: 8px;
  }
  .fsec-h .mode {
    margin-left: auto;
  }
  .frow {
    margin-bottom: 10px;
  }
  .frow:last-child {
    margin-bottom: 0;
  }
  .frow label,
  .frow .flabel {
    display: block;
    font-size: 10.5px;
    letter-spacing: 0.06em;
    text-transform: uppercase;
    color: var(--on-dark-faint);
    margin-bottom: 4px;
  }
  .finput {
    width: 100%;
    background: var(--ink-2);
    border: 1px solid var(--ink-line);
    border-radius: 6px;
    padding: 8px 10px;
    color: var(--on-dark);
    font-family: 'IBM Plex Mono', monospace;
    font-size: 12.5px;
  }
  .finput[readonly] {
    color: var(--on-dark-dim);
    cursor: default;
  }
  .finput::placeholder {
    color: #a9b0a8;
  }
  textarea.finput {
    resize: vertical;
    min-height: 52px;
    line-height: 1.6;
  }
  textarea.finput.mono {
    min-height: 80px;
  }
  .modetoggle {
    display: flex;
    background: var(--ink-2);
    border: 1px solid var(--ink-line);
    border-radius: 7px;
    padding: 2px;
    gap: 2px;
  }
  .modetoggle button {
    flex: 1;
    font-size: 11.5px;
    font-weight: 500;
    color: var(--on-dark-dim);
    padding: 6px;
    border-radius: 5px;
    font-family: 'IBM Plex Mono', monospace;
  }
  .modetoggle button.on.http {
    background: var(--http-bg);
    color: var(--http);
  }
  .modetoggle button.on.command {
    background: var(--cmd-bg);
    color: var(--cmd);
  }
  .modetoggle button:disabled {
    cursor: not-allowed;
  }
  .kvrow {
    display: flex;
    gap: 6px;
    margin-bottom: 6px;
  }
  .kvrow .finput {
    flex: 1;
  }
  .kvrow .ftype {
    flex: 0 0 90px;
  }
  .addrow {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 11.5px;
    font-weight: 500;
    color: var(--accent);
    border: 1px dashed var(--ink-line);
    border-radius: 6px;
    padding: 6px 10px;
    width: 100%;
    justify-content: center;
    margin-top: 2px;
    background: transparent;
  }
  .addrow:disabled {
    color: var(--on-dark-faint);
    cursor: not-allowed;
  }
  .addrow span {
    font-size: 14px;
    line-height: 1;
  }
  .fnone {
    font-size: 11.5px;
    color: var(--on-dark-faint);
    margin-bottom: 8px;
    font-style: italic;
  }

  /* ================= EDITOR: CODE ================= */
  .code {
    font-family: 'IBM Plex Mono', monospace;
    font-size: 12.5px;
    line-height: 1.7;
    padding: 8px 0 40px;
  }
  .ln {
    display: flex;
    white-space: pre;
  }
  .ln:hover {
    background: rgba(0, 0, 0, 0.035);
  }
  .lnum {
    flex-shrink: 0;
    width: 40px;
    text-align: right;
    padding-right: 12px;
    color: #aeb4ac;
    user-select: none;
  }
  .src {
    color: var(--on-dark);
  }
  :global(.code .ck) {
    color: #1a5fb4;
  }
  :global(.code .cs) {
    color: #9a6a1e;
  }
  :global(.code .cc) {
    color: #8a938f;
    font-style: italic;
  }
  :global(.code .cn) {
    color: #217f86;
  }
  :global(.code .cv) {
    color: #b0417f;
  }
  :global(.code .cp) {
    color: #8a949c;
  }

  /* ================= CHAIN PARAMS ================= */
  .cparams {
    border: 1px solid var(--border);
    border-radius: 9px;
    background: var(--panel);
    padding: 12px 14px;
    margin-bottom: 11px;
  }
  .cparams-h {
    display: flex;
    align-items: center;
    gap: 8px;
    font-size: 10px;
    letter-spacing: 0.12em;
    text-transform: uppercase;
    color: var(--dim);
    font-weight: 600;
    margin-bottom: 11px;
  }
  .cparams-h .lockp {
    margin-left: auto;
    font-family: 'IBM Plex Mono', monospace;
    font-size: 10px;
    letter-spacing: 0;
    text-transform: none;
    color: var(--faint);
  }
  .cpgrid {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 11px;
  }
  .cpfield label {
    display: flex;
    align-items: center;
    font-size: 10.5px;
    letter-spacing: 0.02em;
    color: var(--dim);
    margin-bottom: 4px;
  }
  .cpfield .req {
    color: var(--fail);
    margin-left: 2px;
  }
  .cptype {
    font-family: 'IBM Plex Mono', monospace;
    font-size: 8.5px;
    color: var(--faint);
    margin-left: auto;
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }
  .cpin {
    width: 100%;
    background: #fff;
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 7px 9px;
    font-family: 'IBM Plex Mono', monospace;
    font-size: 12px;
    color: var(--text);
  }
  .cpin:focus {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  .cpdesc {
    font-size: 10px;
    color: var(--faint);
    margin-top: 3px;
  }
  .pwwrap {
    display: flex;
    gap: 6px;
  }
  .pwwrap .cpin {
    flex: 1;
  }
  .pwtoggle {
    flex-shrink: 0;
    font-size: 10px;
    color: var(--accent-deep);
    border: 1px solid var(--border);
    border-radius: 6px;
    padding: 0 9px;
    background: #fff;
  }
  .pwtoggle:hover {
    border-color: var(--accent);
  }
  .boolrow {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 5px 0;
  }
  .boolrow span {
    font-size: 12px;
    color: var(--dim);
  }
  .toggle {
    width: 38px;
    height: 22px;
    border-radius: 20px;
    background: var(--border);
    position: relative;
    transition: 0.15s;
    flex-shrink: 0;
    border: none;
  }
  .toggle.on {
    background: var(--accent);
  }
  .toggle::after {
    content: '';
    position: absolute;
    top: 2px;
    left: 2px;
    width: 18px;
    height: 18px;
    border-radius: 50%;
    background: #fff;
    transition: 0.15s;
    box-shadow: 0 1px 2px rgba(0, 0, 0, 0.2);
  }
  .toggle.on::after {
    transform: translateX(16px);
  }

  /* ================= LOG LINES ================= */
  .logline {
    white-space: pre-wrap;
  }
  .logline :global(b) {
    color: var(--on-dark);
    font-weight: 500;
  }
  .logline .lt {
    color: #a6ada6;
    margin-right: 8px;
  }
  .logline.dim {
    color: var(--on-dark-faint);
  }
  .logline.accent {
    color: var(--syn-var, #b0417f);
  }

  /* ================= VARS INSPECTOR ================= */
  .varbody {
    padding: 6px 12px 30px;
  }
  .vgroup {
    margin-top: 14px;
  }
  .vgroup-h {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 10px;
    letter-spacing: 0.1em;
    text-transform: uppercase;
    color: var(--faint);
    font-weight: 600;
    margin-bottom: 7px;
  }
  .vgroup-h .scope {
    margin-left: auto;
    font-family: 'IBM Plex Mono', monospace;
    letter-spacing: 0;
    text-transform: none;
    font-size: 10px;
    color: var(--accent-deep);
    background: var(--accent-bg);
    padding: 1px 6px;
    border-radius: 4px;
  }
  .vgroup-h .scope.lock {
    color: var(--dim);
    background: var(--idle-bg);
  }
  .vrow {
    display: flex;
    align-items: baseline;
    gap: 8px;
    padding: 5px 0;
    border-bottom: 1px solid var(--border-2);
  }
  .vrow:last-child {
    border-bottom: none;
  }
  .vkey {
    font-family: 'IBM Plex Mono', monospace;
    font-size: 11.5px;
    color: var(--dim);
    flex-shrink: 0;
    min-width: 72px;
  }
  .vval {
    font-family: 'IBM Plex Mono', monospace;
    font-size: 11.5px;
    color: var(--text);
    word-break: break-all;
  }
  .vval.locked {
    color: var(--dim);
  }
  .vdesc {
    font-size: 10.5px;
    color: var(--faint);
    line-height: 1.3;
    margin-top: 1px;
  }
  .reveal {
    flex-shrink: 0;
    font-size: 10px;
    color: var(--accent-deep);
    border: 1px solid var(--border);
    border-radius: 4px;
    padding: 1px 6px;
    background: #fff;
  }
  .reveal:hover {
    border-color: var(--accent);
  }
  .vempty {
    font-size: 11.5px;
    color: var(--faint);
    font-style: italic;
    padding: 8px 0;
  }

  /* Preview card as button (jump-to-edit) */
  .pv-tc {
    display: block;
    width: 100%;
    text-align: left;
    cursor: pointer;
    border-left: 3px solid var(--border);
    transition: border-color 0.15s;
  }
  .pv-tc.sel {
    border-left-color: var(--accent);
    box-shadow: 0 0 0 1px var(--accent-bg);
  }
  .pv-tc:hover:not(.sel) {
    border-left-color: var(--dim);
  }
</style>
