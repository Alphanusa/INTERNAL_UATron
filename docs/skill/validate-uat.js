#!/usr/bin/env node
/*
 * validate-uat.js — validator uat.yml untuk UATron
 *
 * Usage:
 *   node scripts/validate-uat.js path/to/uat.yml
 *   node scripts/validate-uat.js --help
 *
 * Dependency:
 *   npm install --save-dev js-yaml
 *
 * Exit code:
 *   0  → valid (mungkin ada warning)
 *   1  → ada error
 *   2  → argumen salah / file tidak ditemukan / js-yaml tidak terpasang
 */

'use strict';

const fs = require('fs');
const path = require('path');

// ---------- CLI ----------

function printHelp() {
  const help = [
    'validate-uat.js — validator uat.yml untuk UATron',
    '',
    'Usage:',
    '  node scripts/validate-uat.js <path/to/uat.yml>',
    '  node scripts/validate-uat.js --help',
    '',
    'Flags:',
    '  --no-warnings       Sembunyikan warning; hanya tampilkan error.',
    '  --strict            Warning dihitung sebagai error (exit 1).',
    '  --json              Output hasil dalam format JSON.',
    '  --help, -h          Tampilkan bantuan ini.',
    '',
    'Yang divalidasi:',
    '  - Top-level: version, name, chains (minimal 1).',
    '  - Block-style only: menolak flow [..] / {..} inline.',
    '  - Tiap test: id unik, name, mode, blok mode sesuai (http/command).',
    '  - Deklarasi input: type valid, options untuk select, sensitive rules.',
    '  - Referensi ${global.x} / ${params.x} / ${os.x} / ${env.name}',
    '    menunjuk ke deklarasi yang ada.',
    '  - Tidak ada operator/fungsi di ${...} (lookup saja).',
    '',
    'Exit code: 0=valid, 1=error, 2=usage/setup.',
  ].join('\n');
  process.stdout.write(help + '\n');
}

function parseArgs(argv) {
  const opts = {
    file: null,
    noWarnings: false,
    strict: false,
    json: false,
    help: false,
  };
  const rest = [];
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--help' || a === '-h') opts.help = true;
    else if (a === '--no-warnings') opts.noWarnings = true;
    else if (a === '--strict') opts.strict = true;
    else if (a === '--json') opts.json = true;
    else if (a.startsWith('--')) {
      process.stderr.write(`Flag tidak dikenal: ${a}\n`);
      process.exit(2);
    } else rest.push(a);
  }
  if (rest.length > 0) opts.file = rest[0];
  return opts;
}

// ---------- js-yaml loader ----------

function loadYamlLib() {
  // Cari js-yaml relatif ke script dulu, lalu ke cwd.
  const candidates = [
    path.join(__dirname, 'node_modules', 'js-yaml'),
    path.join(__dirname, '..', 'node_modules', 'js-yaml'),
    path.join(process.cwd(), 'node_modules', 'js-yaml'),
  ];
  for (const c of candidates) {
    try {
      return require(c);
    } catch (_) { /* try next */ }
  }
  try {
    return require('js-yaml');
  } catch (e) {
    process.stderr.write(
      "js-yaml tidak terpasang.\n" +
      "Jalankan: npm install --save-dev js-yaml\n"
    );
    process.exit(2);
  }
}

// ---------- reporter ----------

class Reporter {
  constructor() {
    this.errors = [];
    this.warnings = [];
  }
  err(path, message) { this.errors.push({ path, message }); }
  warn(path, message) { this.warnings.push({ path, message }); }
  hasError() { return this.errors.length > 0; }
}

function fmtPath(p) {
  return p.length === 0 ? '(root)' : p.join('.');
}

// ---------- flow-style detector ----------

// Menolak [..]/{..} inline. Multi-line dan komentar dihormati agar tidak
// keliru menandai literal string ("[a, b]") sebagai flow style.
function detectFlowStyle(source, reporter) {
  const lines = source.split(/\r?\n/);
  let inBlockScalar = false;
  let blockScalarIndent = -1;

  const stripStringsAndComments = (line) => {
    let out = '';
    let i = 0;
    while (i < line.length) {
      const ch = line[i];
      if (ch === '#') break;
      if (ch === '"' || ch === "'") {
        const quote = ch;
        out += ' ';
        i++;
        while (i < line.length) {
          if (line[i] === '\\' && quote === '"' && i + 1 < line.length) {
            out += '  ';
            i += 2;
            continue;
          }
          if (line[i] === quote) { out += ' '; i++; break; }
          out += ' ';
          i++;
        }
        continue;
      }
      out += ch;
      i++;
    }
    return out;
  };

  for (let idx = 0; idx < lines.length; idx++) {
    const raw = lines[idx];
    const lineNum = idx + 1;

    // Handle block scalar (| or >) — skip its body.
    if (inBlockScalar) {
      const indent = raw.match(/^(\s*)/)[1].length;
      if (raw.trim() === '' || indent > blockScalarIndent) continue;
      inBlockScalar = false;
    }
    if (/(^|:\s*)[|>][-+]?\s*(#.*)?$/.test(raw.replace(/#.*$/, '$&'))) {
      inBlockScalar = true;
      blockScalarIndent = raw.match(/^(\s*)/)[1].length;
    }

    const cleaned = stripStringsAndComments(raw);

    // Skip lines that are pure comment or blank after cleaning.
    if (cleaned.trim() === '') continue;

    // Ignore document markers.
    if (/^---\s*$/.test(cleaned) || /^\.\.\.\s*$/.test(cleaned)) continue;

    if (/\[.*\]/.test(cleaned)) {
      reporter.err(
        [`line ${lineNum}`],
        `Flow sequence ("[..]") tidak diizinkan — pakai block style ("- item" per baris). Line: ${raw.trim()}`
      );
    }
    if (/\{.*\}/.test(cleaned)) {
      reporter.err(
        [`line ${lineNum}`],
        `Flow mapping ("{..}") tidak diizinkan — pakai block style (satu key per baris). Line: ${raw.trim()}`
      );
    }
  }
}

// ---------- helpers ----------

const VALID_TYPES = new Set(['text', 'password', 'select', 'boolean', 'number']);
const VALID_METHODS = new Set(['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS']);
const VALID_MODES = new Set(['http', 'command']);
const TIMEOUT_RE = /^\d+(\.\d+)?(ns|us|µs|ms|s|m|h)$/;
const PLACEHOLDER_RE = /\$\{([^}]*)\}/g;
const IDENT_RE = /^[A-Za-z_][A-Za-z0-9_]*$/;

function isObject(v) {
  return v !== null && typeof v === 'object' && !Array.isArray(v);
}

function walkStrings(node, visit, pathArr) {
  const p = pathArr || [];
  if (typeof node === 'string') {
    visit(node, p);
    return;
  }
  if (Array.isArray(node)) {
    node.forEach((v, i) => walkStrings(v, visit, p.concat(String(i))));
    return;
  }
  if (isObject(node)) {
    for (const k of Object.keys(node)) {
      walkStrings(node[k], visit, p.concat(k));
    }
  }
}

function validatePlaceholders(str, path, ctx, reporter, opts) {
  // opts.allowVars: false = context resolves early (config.http, base_url path).
  // opts.allowedNamespaces: subset of ['global','params','vars','os','env'].
  PLACEHOLDER_RE.lastIndex = 0;
  let m;
  while ((m = PLACEHOLDER_RE.exec(str)) !== null) {
    const raw = m[0];
    const inner = m[1].trim();

    // Escape: $${ appears as ${...} inside a $$-prefixed sequence — the source
    // must contain "$${" literally. We inspect the char before m.index to see
    // if it is "$", meaning the whole thing is escaped.
    if (m.index > 0 && str[m.index - 1] === '$') {
      // "$${...}" — literal, skip.
      continue;
    }

    if (inner === '') {
      reporter.err(path, `Placeholder kosong "${raw}".`);
      continue;
    }

    // Operator/function detection — templating is LOOKUP ONLY.
    if (/[+\-*/%<>!=?:()]/.test(inner)) {
      reporter.err(
        path,
        `Placeholder "${raw}" mengandung operator/fungsi. Templating hanya lookup — pindahkan logika ke pre_script/post_script, simpan ke vars.`
      );
      continue;
    }

    const parts = inner.split('.');
    if (parts.length < 2) {
      reporter.err(
        path,
        `Placeholder "${raw}" tidak punya namespace. Format: \${global.x} / \${params.x} / \${vars.x} / \${os.x} / \${env.name}.`
      );
      continue;
    }
    const ns = parts[0];
    const key = parts.slice(1).join('.');

    if (opts.allowedNamespaces && !opts.allowedNamespaces.has(ns)) {
      reporter.err(
        path,
        `Placeholder "${raw}" memakai namespace "${ns}" yang tidak diizinkan di sini (dibolehkan: ${[...opts.allowedNamespaces].join(', ')}).`
      );
      continue;
    }

    if (!['global', 'params', 'vars', 'os', 'env'].includes(ns)) {
      reporter.err(
        path,
        `Placeholder "${raw}" pakai namespace "${ns}" yang tidak dikenal. Valid: global, params, vars, os, env.`
      );
      continue;
    }

    if (ns === 'env') {
      if (key !== 'name') {
        reporter.err(path, `Placeholder "${raw}" — hanya \${env.name} yang tersedia untuk namespace env.`);
      }
      continue;
    }

    // Warn on nested deep-access — templating is a flat lookup.
    if (parts.length > 2) {
      reporter.warn(
        path,
        `Placeholder "${raw}" memakai dot-navigation ("${key}"). Templating hanya flat lookup — akses nested taruh di script → vars.`
      );
    }

    const baseKey = parts[1];
    if (!IDENT_RE.test(baseKey)) {
      reporter.warn(path, `Placeholder "${raw}" — key "${baseKey}" bukan identifier valid.`);
      continue;
    }

    if (ns === 'global') {
      if (!ctx.globals.has(baseKey)) {
        reporter.err(path, `Placeholder "${raw}" merujuk global.${baseKey} yang tidak dideklarasikan di config.global.`);
      }
    } else if (ns === 'params') {
      if (!ctx.paramsAvailable.has(baseKey)) {
        reporter.err(
          path,
          `Placeholder "${raw}" merujuk params.${baseKey} yang tidak dideklarasikan di chain.params atau test.params.`
        );
      }
    } else if (ns === 'vars') {
      if (!opts.allowVars) {
        reporter.err(
          path,
          `Placeholder "${raw}" pakai \${vars.x} di konteks yang di-resolve dini (config.http). Hanya \${global.x}, \${os.x}, \${env.name} yang boleh di sini.`
        );
      }
      // vars boleh dibuat script tanpa deklarasi — tidak ada validasi keras.
      if (!ctx.varsDeclared.has(baseKey) && !ctx.varsWrittenInPreScript.has(baseKey)) {
        // Info-only: agar authoring bagus, sarankan dokumentasi.
        // Silent to avoid noise; enable with future --hint flag.
      }
    } else if (ns === 'os') {
      // OS env vars tidak dideklarasikan di yaml — tidak ada validasi keras.
    }
  }
}

// ---------- input schema ----------

function validateInputMap(map, pathArr, kind, reporter) {
  if (!isObject(map)) {
    reporter.err(pathArr, `Diharapkan map deklarasi ${kind}, dapat ${Array.isArray(map) ? 'array' : typeof map}.`);
    return new Set();
  }
  const declared = new Set();
  for (const name of Object.keys(map)) {
    const spec = map[name];
    const p = pathArr.concat(name);
    if (!IDENT_RE.test(name)) {
      reporter.warn(p, `Nama "${name}" sebaiknya identifier (huruf/angka/underscore, tidak diawali angka).`);
    }
    declared.add(name);

    if (!isObject(spec)) {
      // For vars declaration, an empty object is OK. Others require type.
      if (kind === 'vars') continue;
      reporter.err(p, `Deklarasi ${kind}.${name} harus object dengan minimal field "type".`);
      continue;
    }

    if (kind === 'vars') {
      // vars declaration is documentation — only description/sensitive allowed.
      for (const k of Object.keys(spec)) {
        if (!['description', 'sensitive'].includes(k)) {
          reporter.warn(p.concat(k), `Field "${k}" tidak relevan untuk deklarasi vars (hanya description & sensitive yang berpengaruh).`);
        }
      }
      continue;
    }

    if (!('type' in spec)) {
      reporter.err(p, `${kind}.${name} tidak punya field "type".`);
    } else if (!VALID_TYPES.has(spec.type)) {
      reporter.err(p.concat('type'), `type "${spec.type}" tidak valid. Valid: ${[...VALID_TYPES].join(', ')}.`);
    }

    if (spec.type === 'select') {
      if (!Array.isArray(spec.options) || spec.options.length === 0) {
        reporter.err(p.concat('options'), `type: select wajib punya "options" (array non-kosong, block-style).`);
      } else {
        spec.options.forEach((opt, i) => {
          if (typeof opt !== 'string') {
            reporter.warn(p.concat('options', String(i)), `Option[${i}] sebaiknya string.`);
          }
        });
      }
    } else if ('options' in spec) {
      reporter.warn(p.concat('options'), `Field "options" hanya berlaku untuk type: select.`);
    }

    if (spec.type === 'password' && 'default' in spec && spec.default !== '' && spec.default != null) {
      reporter.warn(
        p.concat('default'),
        `type: password sebaiknya tidak punya default berisi rahasia — biarkan "" dan isi via UI (atau pakai \${os.X}).`
      );
    }

    if (spec.sensitive === true && kind === 'global' && spec.default && spec.default !== '') {
      reporter.warn(
        p.concat('default'),
        `global.${name} bertanda sensitive dengan default non-kosong — kredensial akan tersimpan di uat.yml (kemungkinan ter-commit).`
      );
    }

    if ('description' in spec && typeof spec.description !== 'string') {
      reporter.err(p.concat('description'), `"description" harus string.`);
    }
  }
  return declared;
}

// ---------- pre_script static "vars writes" ----------

function collectVarsWrites(script) {
  const s = new Set();
  if (typeof script !== 'string') return s;
  const re = /vars\.([A-Za-z_][A-Za-z0-9_]*)\s*=/g;
  let m;
  while ((m = re.exec(script)) !== null) s.add(m[1]);
  return s;
}

// ---------- top-level ----------

function validateConfig(doc, reporter) {
  const ctxGlobals = new Set();

  if (!isObject(doc)) {
    reporter.err([], 'Root document harus map (block-style YAML).');
    return { globals: ctxGlobals };
  }

  if (!('version' in doc)) reporter.err(['version'], 'Field "version" wajib.');
  else if (typeof doc.version !== 'string') reporter.err(['version'], '"version" harus string (mis. "1").');

  if (!('name' in doc)) reporter.err(['name'], 'Field "name" wajib.');
  else if (typeof doc.name !== 'string' || doc.name.trim() === '') {
    reporter.err(['name'], '"name" harus string non-kosong.');
  }

  if ('config' in doc) {
    const c = doc.config;
    if (!isObject(c)) {
      reporter.err(['config'], '"config" harus map.');
    } else {
      if ('http' in c) {
        const h = c.http;
        if (!isObject(h)) reporter.err(['config', 'http'], '"config.http" harus map.');
        else if ('timeout' in h) {
          if (typeof h.timeout !== 'string' || !TIMEOUT_RE.test(h.timeout)) {
            reporter.err(
              ['config', 'http', 'timeout'],
              `"timeout" harus string durasi (contoh: "30s", "1m"). Dapat: ${JSON.stringify(h.timeout)}.`
            );
          }
        }
      }
      if ('global' in c) {
        const g = validateInputMap(c.global, ['config', 'global'], 'global', reporter);
        g.forEach((v) => ctxGlobals.add(v));
      }
    }
  }

  if (!('chains' in doc)) reporter.err(['chains'], 'Field "chains" wajib (minimal 1 chain).');
  else if (!Array.isArray(doc.chains)) reporter.err(['chains'], '"chains" harus array (block-style).');
  else if (doc.chains.length === 0) reporter.err(['chains'], 'Minimal harus ada 1 chain.');

  return { globals: ctxGlobals };
}

function validateTest(test, chainPath, chainParams, ctx, reporter, seenIds) {
  const p = chainPath;

  if (!isObject(test)) {
    reporter.err(p, 'Test harus map.');
    return;
  }

  if (!('id' in test) || typeof test.id !== 'string' || test.id.trim() === '') {
    reporter.err(p.concat('id'), 'Test wajib punya "id" berupa string non-kosong.');
  } else {
    if (seenIds.has(test.id)) {
      reporter.err(p.concat('id'), `Test id "${test.id}" duplikat di file ini.`);
    } else {
      seenIds.add(test.id);
    }
  }

  if (!('name' in test) || typeof test.name !== 'string' || test.name.trim() === '') {
    reporter.err(p.concat('name'), 'Test wajib punya "name".');
  }

  if (!('mode' in test)) {
    reporter.err(p.concat('mode'), 'Test wajib punya "mode": "http" atau "command".');
  } else if (!VALID_MODES.has(test.mode)) {
    reporter.err(p.concat('mode'), `"mode" harus salah satu dari: ${[...VALID_MODES].join(', ')}.`);
  }

  if ('module' in test && typeof test.module !== 'string') {
    reporter.err(p.concat('module'), '"module" harus string.');
  }

  ['description', 'expected'].forEach((k) => {
    if (k in test && typeof test[k] !== 'string') {
      reporter.err(p.concat(k), `"${k}" harus string (boleh block scalar |).`);
    }
  });

  ['preconditions', 'steps'].forEach((k) => {
    if (k in test) {
      if (!Array.isArray(test[k])) {
        reporter.err(p.concat(k), `"${k}" harus array string (block-style).`);
      } else {
        test[k].forEach((s, i) => {
          if (typeof s !== 'string') reporter.err(p.concat(k, String(i)), `${k}[${i}] harus string.`);
        });
      }
    }
  });

  // Test-level params.
  const testParams = 'params' in test
    ? validateInputMap(test.params, p.concat('params'), 'params', reporter)
    : new Set();

  const paramsAvailable = new Set([...chainParams, ...testParams]);

  // Vars declared (chain-level) + writes seen in pre_script (for looser warnings).
  const varsWrittenInPreScript = collectVarsWrites(test.pre_script);

  const localCtx = {
    globals: ctx.globals,
    paramsAvailable,
    varsDeclared: ctx.varsDeclared,
    varsWrittenInPreScript,
  };

  // Scripts — string check only; goja will run them.
  ['pre_script', 'post_script'].forEach((k) => {
    if (k in test && typeof test[k] !== 'string') {
      reporter.err(p.concat(k), `"${k}" harus string (JavaScript).`);
    } else if (typeof test[k] === 'string') {
      const s = test[k];
      if (/\brequire\s*\(/.test(s)) {
        reporter.err(p.concat(k), `Script memanggil require(...) — sandbox goja tidak mengizinkan require/fs/network.`);
      }
      if (/\bfetch\s*\(/.test(s) || /\bXMLHttpRequest\b/.test(s)) {
        reporter.err(p.concat(k), `Script memanggil fetch/XHR — sandbox goja tidak mengizinkan network access.`);
      }
      if (/\bimport\s+/.test(s)) {
        reporter.err(p.concat(k), `Script memakai "import" — tidak didukung.`);
      }
      if (/\bprocess\.env\b/.test(s)) {
        reporter.warn(p.concat(k), `Script pakai process.env — pakai \${os.X} di template, atau baca dari params/global.`);
      }
    }
  });

  // Mode-specific validation.
  if (test.mode === 'http') {
    if (!('http' in test) || !isObject(test.http)) {
      reporter.err(p.concat('http'), 'mode: http wajib punya blok "http".');
    } else {
      const h = test.http;
      if (!('method' in h) || typeof h.method !== 'string' || !VALID_METHODS.has(h.method.toUpperCase())) {
        reporter.err(p.concat('http', 'method'), `"method" wajib dan salah satu dari: ${[...VALID_METHODS].join(', ')}.`);
      }
      if (!('url' in h) || typeof h.url !== 'string' || h.url.trim() === '') {
        reporter.err(p.concat('http', 'url'), '"url" wajib non-kosong.');
      }
      if ('headers' in h) {
        if (!isObject(h.headers)) reporter.err(p.concat('http', 'headers'), '"headers" harus map (block-style).');
        else {
          for (const hk of Object.keys(h.headers)) {
            if (typeof h.headers[hk] !== 'string') {
              reporter.err(p.concat('http', 'headers', hk), `Nilai header "${hk}" harus string.`);
            }
          }
        }
      }
    }
    if ('command' in test) {
      reporter.warn(p.concat('command'), 'Test mode: http tetapi punya blok "command" — akan diabaikan runtime.');
    }
  } else if (test.mode === 'command') {
    if (!('command' in test) || !isObject(test.command)) {
      reporter.err(p.concat('command'), 'mode: command wajib punya blok "command".');
    } else {
      const c = test.command;
      if (!('exec' in c) || typeof c.exec !== 'string' || c.exec.trim() === '') {
        reporter.err(p.concat('command', 'exec'), '"exec" wajib non-kosong.');
      }
      if ('args' in c) {
        if (!Array.isArray(c.args)) reporter.err(p.concat('command', 'args'), '"args" harus array string (block-style).');
        else c.args.forEach((a, i) => {
          if (typeof a !== 'string') reporter.err(p.concat('command', 'args', String(i)), `args[${i}] harus string.`);
        });
      }
      if ('cwd' in c && typeof c.cwd !== 'string') reporter.err(p.concat('command', 'cwd'), '"cwd" harus string.');
      if ('stdin' in c && typeof c.stdin !== 'string') reporter.err(p.concat('command', 'stdin'), '"stdin" harus string.');
      if ('env' in c) {
        if (!isObject(c.env)) reporter.err(p.concat('command', 'env'), '"env" harus map (block-style).');
        else {
          for (const ek of Object.keys(c.env)) {
            if (typeof c.env[ek] !== 'string') reporter.err(p.concat('command', 'env', ek), `env["${ek}"] harus string.`);
          }
        }
      }
    }
    if ('http' in test) {
      reporter.warn(p.concat('http'), 'Test mode: command tetapi punya blok "http" — akan diabaikan runtime.');
    }
  }

  // Walk all string fields to validate ${...} references.
  walkStrings(test, (str, sp) => {
    validatePlaceholders(str, p.concat(sp), localCtx, reporter, {
      allowVars: true,
      allowedNamespaces: new Set(['global', 'params', 'vars', 'os', 'env']),
    });
  });
}

function validateChain(chain, i, ctx, reporter) {
  const p = ['chains', String(i)];
  if (!isObject(chain)) {
    reporter.err(p, 'Chain harus map.');
    return;
  }
  if (!('name' in chain) || typeof chain.name !== 'string' || chain.name.trim() === '') {
    reporter.err(p.concat('name'), 'Chain wajib punya "name" berupa string non-kosong.');
  }

  const chainParams = 'params' in chain
    ? validateInputMap(chain.params, p.concat('params'), 'params', reporter)
    : new Set();

  const varsDeclared = 'vars' in chain
    ? validateInputMap(chain.vars, p.concat('vars'), 'vars', reporter)
    : new Set();

  const chainCtx = {
    globals: ctx.globals,
    chainParams,
    varsDeclared,
  };

  if (!('tests' in chain) || !Array.isArray(chain.tests)) {
    reporter.err(p.concat('tests'), 'Chain wajib punya "tests" berupa array (block-style).');
    return;
  }
  if (chain.tests.length === 0) {
    reporter.err(p.concat('tests'), 'Chain wajib punya minimal 1 test.');
    return;
  }

  chain.tests.forEach((test, ti) => {
    validateTest(test, p.concat('tests', String(ti)), chainParams, {
      globals: ctx.globals,
      varsDeclared,
    }, reporter, ctx.seenIds);
  });
}

// ---------- driver ----------

function run() {
  const opts = parseArgs(process.argv.slice(2));
  if (opts.help) { printHelp(); process.exit(0); }
  if (!opts.file) {
    process.stderr.write('Path uat.yml wajib. Coba: node scripts/validate-uat.js path/to/uat.yml\n');
    process.exit(2);
  }
  const filePath = path.resolve(opts.file);
  if (!fs.existsSync(filePath)) {
    process.stderr.write(`File tidak ditemukan: ${filePath}\n`);
    process.exit(2);
  }

  const yaml = loadYamlLib();
  const source = fs.readFileSync(filePath, 'utf8');

  const reporter = new Reporter();

  // Step 1 — detect flow style before YAML parse.
  detectFlowStyle(source, reporter);

  // Step 2 — parse YAML.
  let doc;
  try {
    doc = yaml.load(source, { schema: yaml.CORE_SCHEMA });
  } catch (e) {
    const line = (e.mark && typeof e.mark.line === 'number') ? (e.mark.line + 1) : '?';
    reporter.err([`line ${line}`], `Gagal parse YAML: ${e.reason || e.message}`);
    emit(reporter, opts, filePath);
    process.exit(1);
  }

  if (doc === null || doc === undefined) {
    reporter.err([], 'YAML kosong.');
    emit(reporter, opts, filePath);
    process.exit(1);
  }

  // Step 3 — top-level.
  const { globals } = validateConfig(doc, reporter);

  // Step 4 — chains.
  if (isObject(doc) && Array.isArray(doc.chains)) {
    const ctx = { globals, seenIds: new Set() };
    doc.chains.forEach((chain, i) => validateChain(chain, i, ctx, reporter));
  }

  emit(reporter, opts, filePath);

  const failed = reporter.hasError() || (opts.strict && reporter.warnings.length > 0);
  process.exit(failed ? 1 : 0);
}

function emit(reporter, opts, filePath) {
  if (opts.json) {
    const payload = {
      file: filePath,
      errors: reporter.errors.map((e) => ({ path: fmtPath(e.path), message: e.message })),
      warnings: opts.noWarnings ? [] : reporter.warnings.map((w) => ({ path: fmtPath(w.path), message: w.message })),
    };
    payload.ok = reporter.errors.length === 0;
    process.stdout.write(JSON.stringify(payload, null, 2) + '\n');
    return;
  }

  const rel = path.relative(process.cwd(), filePath) || filePath;
  const lines = [];
  lines.push(`Validating: ${rel}`);
  lines.push('');

  if (reporter.errors.length === 0 && reporter.warnings.length === 0) {
    lines.push('OK — tidak ada issue.');
    process.stdout.write(lines.join('\n') + '\n');
    return;
  }

  if (reporter.errors.length > 0) {
    lines.push(`ERROR (${reporter.errors.length}):`);
    for (const e of reporter.errors) lines.push(`  - [${fmtPath(e.path)}] ${e.message}`);
    lines.push('');
  }

  if (!opts.noWarnings && reporter.warnings.length > 0) {
    lines.push(`WARNING (${reporter.warnings.length}):`);
    for (const w of reporter.warnings) lines.push(`  - [${fmtPath(w.path)}] ${w.message}`);
    lines.push('');
  }

  if (reporter.errors.length === 0) {
    lines.push('OK dengan warning.');
  } else {
    lines.push('GAGAL — perbaiki ERROR di atas.');
  }
  process.stdout.write(lines.join('\n') + '\n');
}

run();
