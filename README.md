# UATron

**Desktop app untuk User Acceptance Testing (UAT) orchestration.**
Rangkai skenario yang mencampur **perintah shell (`command`)** dan **panggilan HTTP
(`http`)** dalam satu alur, jalankan, lalu **tester menilai sendiri** hasilnya
(Pass / Failed / Skip + catatan).

> Aplikasi ini saat ini **hanya mendukung Windows**. Build untuk macOS / Linux
> akan menyusul.

---

## Daftar isi

- [Apa itu UATron](#apa-itu-uatron)
- [Untuk siapa](#untuk-siapa)
- [Pembeda dari API tester lain](#pembeda-dari-api-tester-lain)
- [Instalasi (Windows)](#instalasi-windows)
- [Quick Start](#quick-start)
- [Konsep inti](#konsep-inti)
- [Menulis `uat.yml`](#menulis-uatyml)
  - [Struktur file](#1-struktur-file)
  - [Aturan wajib block-style](#2-aturan-wajib-block-style)
  - [Skema `global` (input se-yaml)](#3-skema-global-input-se-yaml)
  - [Skema `chain`](#4-skema-chain)
  - [Skema `test` — mode `http`](#5-skema-test--mode-http)
  - [Skema `test` — mode `command`](#6-skema-test--mode-command)
  - [Model variabel & scoping](#7-model-variabel--scoping)
  - [Templating `${...}`](#8-templating-)
  - [Scripting (`pre_script` / `post_script`)](#9-scripting-pre_script--post_script)
  - [Cheat sheet do & don't](#10-cheat-sheet-do--dont)
- [Environment & cache](#environment--cache)
- [Verdict (penilaian manusia)](#verdict-penilaian-manusia)
- [Export](#export)
- [Validasi lokal](#validasi-lokal)
- [SKILL.md untuk proyek Anda](#skillmd-untuk-proyek-anda)
- [Untuk kontributor (dev)](#untuk-kontributor-dev)
- [Troubleshooting](#troubleshooting)
- [Lisensi](#lisensi)

---

## Apa itu UATron

UATron menjalankan **skenario UAT** yang biasanya kamu tuliskan di dokumen Word:
pra-syarat, langkah-langkah, hasil yang diharapkan, lalu tester ceklis hasilnya.
Bedanya, di UATron langkahnya bisa **beneran dieksekusi** — sebagian lewat HTTP
(`POST /login`), sebagian lewat command shell (`.\seed.exe product`, `psql`,
`kubectl`, dll.), dan hasil aktualnya ditampilkan langsung supaya tester tinggal
memutuskan **Pass / Failed / Skip**.

Definisi skenario disimpan di satu file **`uat.yml`** yang bisa masuk repo Git.
Environment (staging / prod) dan verdict tersimpan **di sisi aplikasi**
(cache tersembunyi, gitignored) — jadi `uat.yml` tetap bersih dan aman di-share.

## Untuk siapa

- **QA / tester** yang perlu menjalankan skenario UAT lintas layer (infra + API)
  dan memberikan sign-off.
- **Backend engineer** yang butuh skenario reproducible untuk demo /
  regression test.
- **Tim yang menyimpan kebutuhan UAT di Git** dan ingin hasil sign-off dalam
  format yang bisa di-export.

## Pembeda dari API tester lain

Postman, Bruno, Insomnia, `atest`, Tavern — semuanya bagus untuk API testing.
UATron beda dalam tiga hal:

1. **Command + HTTP di satu skenario.** Satu chain bisa: jalankan migration
   (command) → login (http) → cek row di DB (command) → verifikasi endpoint
   (http). Tidak perlu jumping antar tool.
2. **Verdict manusia, bukan assertion otomatis.** Tester yang memutuskan pass /
   failed. Ini cocok untuk UAT / sign-off, bukan CI unit test.
3. **GUI desktop dengan dokumen ter-render.** `description`, `preconditions`,
   `steps`, `expected` tampil sebagai dokumen — bukan cuma request builder.

---

## Instalasi (Windows)

### Opsi 1 — Pakai installer (untuk end user)

1. Download `UATron-<versi>-windows-amd64.exe` dari halaman
   [Releases](../../releases).
2. Jalankan installer. Aplikasi terpasang di `%LOCALAPPDATA%\Programs\UATron`.
3. Buka dari Start Menu → **UATron**.

Windows Defender / SmartScreen mungkin menampilkan warning pertama kali karena
binary belum ditandatangani code-signing certificate. Klik **More info →
Run anyway**.

### Opsi 2 — Build sendiri dari source

Prasyarat: Go ≥ 1.22, Node.js ≥ 20, dan
[Wails v3 CLI](https://v3alpha.wails.io/getting-started/installation/).

```powershell
git clone https://github.com/alphanusa/internal_uatron.git
cd internal_uatron
wails3 build
```

Binary output ada di `bin\uatron.exe`.

---

## Quick Start

1. **Buat folder project baru**, mis. `payment-uat\`, isinya cukup satu file
   `uat.yml` (contoh minimum di [Menulis uat.yml](#menulis-uatyml)).
2. Buka UATron → **File → Open** → pilih folder itu.
   - UATron langsung membuka tab **Run** (karena project sudah ada).
   - Environment `default` otomatis muncul, nilainya diambil dari `default` di
     yaml.
3. Isi nilai `sensitive` (mis. `admin_password`) di panel Environment — nilai
   ini **tidak** akan masuk `uat.yml`, disimpan di cache tersembunyi.
4. Isi **Chain params** kalau ada.
5. Klik **Run all** — lihat panel Log realtime dan Hasil aktual per test.
6. Untuk tiap test, pilih verdict **Pass / Failed / Skip** + catatan.
7. **File → Export** → dialog akan menanyakan apakah kredensial di-redact.
   Hasil export bisa jadi lampiran sign-off.

Alur **File → New** langsung membuka tab **Build** (fokus menyusun definisi).

---

## Konsep inti

| Istilah | Arti singkat |
| --- | --- |
| **Chain** | Satu skenario mandiri berisi urutan test. Terisolasi — punya `vars` runtime sendiri. |
| **Test** | Satu langkah dalam chain. Bermode `http` atau `command`. |
| **Global** | Input se-yaml (mis. `base_url`, `admin_password`). Nilainya dari environment. |
| **Params** | Input yang diisi user sebelum run — level chain atau level test. |
| **Vars** | State runtime mutable per-chain, ditulis oleh script. |
| **Environment** | Profil bernama (mis. `default`, `prod`) yang memasok nilai `global`. **Hidup di aplikasi**, bukan di yaml. |
| **Verdict** | Penilaian manusia per test: Pass / Failed / Skip + catatan. |

Detail lengkap tiap konsep ada di [`docs/plan.md`](docs/plan.md).

---

## Menulis `uat.yml`

### 1. Struktur file

```yaml
version: "1"
name: "Nama proyek UAT"

config:
  http:
    timeout: 30s
  global:
    # ... deklarasi input se-yaml
    base_url:
      type: text
      default: "https://api-staging.example.com"
      description: "Base URL target"

chains:
  - name: "Chain 1 — deskripsi singkat"
    params: {}          # opsional; input per-chain
    vars: {}            # opsional; deklarasi dokumentasi vars
    tests:
      - id: TC-001
        name: "..."
        mode: http      # atau command
        # ... body test
```

Top level yang **wajib**: `version`, `name`, `chains`.
`config.http.timeout` opsional, default 30 detik.

### 2. Aturan wajib block-style

**Semua struktur pakai block style.** Flow style (`[..]`, `{..}` inline) tidak
diizinkan.

```yaml
# ❌ SALAH — flow style
args: ["-c", "2", "8.8.8.8"]
headers: { Content-Type: "application/json" }

# ✅ BENAR — block style
args:
  - "-c"
  - "2"
  - "8.8.8.8"
headers:
  Content-Type: "application/json"
```

Alasan: UATron menyimpan komentar dan urutan lewat AST parser. Comment
preservation hanya andal via block style. Lint di dalam app akan **menolak**
flow style dengan pesan yang jelas.

### 3. Skema `global` (input se-yaml)

```yaml
config:
  global:
    <nama>:
      type: text | password | select | boolean | number
      default: <nilai default; jadi prefill environment baru>
      description: "penjelasan singkat"
      sensitive: true            # opsional; nilai di-mask di UI
      options:                   # wajib kalau type: select
        - "opsi 1"
        - "opsi 2"
      required: true             # opsional
```

Aturan:

- `type: password` **implisit `sensitive: true`** — kamu tak perlu menuliskan
  keduanya, tapi tidak salah.
- `type: select` **wajib** punya `options` (block-style).
- Nilai `sensitive` **tidak** disimpan di `uat.yml`. Diisi di UI dan tersimpan di
  cache environment (gitignored).
- Referensi di test: `${global.<nama>}`.

### 4. Skema `chain`

```yaml
chains:
  - name: "Nama chain"
    params:              # opsional — input per-chain (skema sama dengan global)
      order_id:
        type: text
        required: true
        description: "ID order yang ditest"
    vars:                # opsional — dokumentasi & masking saja
      product_id:
        description: "ID produk hasil seed"
        sensitive: false
    tests:
      - id: TC-001
        # ...
```

- `params` di chain diisi user **sebelum** run chain.
- `vars` di sini opsional — kamu boleh langsung menulis `vars.foo = ...` di
  script tanpa mendeklarasi. Deklarasi hanya untuk dokumentasi + tanda
  `sensitive`.
- **Chain terisolasi**: `vars` chain A tidak terlihat di chain B. Kalau dua
  urutan test saling butuh output runtime, mereka harus jadi **satu chain**.

### 5. Skema `test` — mode `http`

```yaml
- id: TC-001                       # unik dalam yaml — dipakai di Export & report
  name: "Judul singkat"
  module: "auth"                   # opsional — kategori/grouping
  description: |                   # opsional — dokumentasi manusia
    Penjelasan panjang boleh block scalar (|)
  preconditions:                   # opsional — daftar prasyarat, string per bullet
    - "Backend jalan di ${global.base_url}"
  steps:                           # opsional — langkah tester (dokumentasi)
    - "Set body dengan email + password"
    - "Kirim POST"
  expected: |                      # opsional — acuan tester menilai
    Response 200; response.json memuat accessToken.
  params:                          # opsional — override level test
    amount:
      type: number
      default: 50000
      description: "Nominal (IDR)"
  pre_script: |                    # opsional — JS sebelum interpolasi
    vars.idem_key = "pay-" + Date.now();
  mode: http                       # WAJIB — "http" atau "command"
  http:                            # WAJIB kalau mode: http
    method: GET | POST | PUT | PATCH | DELETE
    url: "${global.base_url}/v1/..."
    headers:                       # opsional
      Content-Type: "application/json"
      Authorization: "Bearer ${vars.access_token}"
    body:                          # opsional — object, array, atau string
      email: "${global.admin_email}"
      amount: "${params.amount}"
  post_script: |                   # opsional — JS setelah capture
    if (response.status === 200) {
      vars.access_token = response.json.accessToken;
    }
```

Aturan mode `http`:

- Field `url` **harus** disusun penuh (`${global.base_url}/path`). Tidak ada
  auto-prefix — tiap test membawa URL sendiri.
- Header per test bersifat lokal — tidak diwarisi dari test sebelumnya.
- `body` bisa object (JSON), array, string, atau angka. Interpolasi tetap
  jalan dan **tipe token utuh dipertahankan** (lihat §8).
- `timeout` diambil dari `config.http.timeout`.

### 6. Skema `test` — mode `command`

```yaml
- id: TC-011
  name: "Seed produk contoh"
  module: "Infra"
  description: "Menambahkan produk untuk diuji"
  expected: "Exit 0; product_id tercetak di stdout"
  mode: command                    # WAJIB
  command:                         # WAJIB kalau mode: command
    exec: ".\\seed.exe"            # path executable; boleh relatif ke cwd
    args:                          # opsional — array string, block-style!
      - "product"
      - "--name=UAT"
    cwd: ".\\scripts"              # opsional — working directory
    env:                           # opsional — env var TAMBAHAN untuk proses ini
      DATABASE_URL: "${os.DATABASE_URL}"
    stdin: |                       # opsional — input stdin
      some payload
  post_script: |
    vars.product_id = result.stdout.trim();
```

Aturan mode `command`:

- Di Windows, pakai `.\` prefix untuk executable relatif dan `\\` (double
  backslash) di string YAML untuk path.
- Untuk built-in `cmd.exe` (mis. `dir`, `echo`), pakai:
  ```yaml
  exec: "cmd.exe"
  args:
    - "/C"
    - "dir"
  ```
- `env` di sini **ditambahkan** ke env process — bukan menggantikan seluruh
  environment.
- Field `result` yang tersedia di `post_script`:
  `exit_code`, `stdout`, `stderr`, `duration_ms`.

### 7. Model variabel & scoping

Empat namespace, masing-masing punya tujuan:

| Namespace | Sumber | Bisa ditulis script? | Contoh referensi |
| --- | --- | --- | --- |
| `global` | Environment aktif memasok nilai; deklarasi di `config.global` | ❌ read-only | `${global.base_url}` |
| `params` | Diisi user di UI (chain params + test params) | ❌ read-only | `${params.amount}` |
| `vars` | Ditulis oleh `pre_script`/`post_script` chain saat ini | ✅ read-write | `${vars.access_token}` |
| `os` | Environment variable OS host (mis. `%DATABASE_URL%`) | ❌ read-only | `${os.DATABASE_URL}` |

Plus built-in **`${env.name}`** = nama environment aktif (mis. `default`,
`prod`).

Aturan tambahan:

- **Test params menimpa chain params** kalau namanya sama (scope terdekat menang).
- **`os` ≠ Environment.** `${os.X}` = env var OS (rahasia yang tak masuk file
  apa pun). Sedangkan **Environment** adalah profil bernama sisi-app yang
  memasok nilai `global`.
- **Chain terisolasi**: `vars` chain A tak terlihat di chain B.
- **Reset `vars`**: Run per-test memakai `vars` sesi saat ini. Run per-chain
  reset `vars` chain itu dulu. Run all reset semua.

### 8. Templating `${...}`

**Lookup saja, bukan logika.** Logika (hitung, format, HMAC) ditaruh di script,
hasilnya ke `vars`, lalu direferensikan `${vars.x}`.

Berlaku di **semua field string**: `url`, header key/value, body string,
`exec`, `args`, `cwd`, `env`, `stdin`.

**Typed interpolation** — kalau nilai satu token `${...}` **utuh** (tidak nempel
teks lain), tipe hasil ikut tipe deklarasinya:

```yaml
params:
  amount:
    type: number
    default: 50000

# ... di body:
body:
  amount: "${params.amount}"          # → 50000  (angka, bukan "50000")
  tag: "order-${params.amount}"       # → "order-50000"  (string, karena nempel)
```

Escape literal `${` dengan `$${`.

Lint tambahan: `config.http.timeout` dan `${global.base_url}` di-resolve paling
awal, jadi **hanya boleh** memakai `${global.x}`, `${os.x}`, `${env.name}`.
`${vars.x}` di sana ditolak.

### 9. Scripting (`pre_script` / `post_script`)

Bahasa: **JavaScript embedded** (runtime `goja`, sandbox — **tidak ada** akses
filesystem / network / require). Timeout interrupt aktif.

```yaml
pre_script: |
  # Dijalankan SEBELUM interpolasi. Konteks: vars (rw), params (r),
  # global (r), os (r).
  vars.idem_key = "pay-" + Date.now();
  if (params.amount > 100000) {
    vars.risk_tier = "high";
  }

post_script: |
  # Dijalankan SETELAH capture. Sama seperti pre_script plus:
  #   - mode http:    response = { status, headers, body, json, duration_ms }
  #   - mode command: result   = { exit_code, stdout, stderr, duration_ms }
  if (response.status === 200 && response.json) {
    vars.access_token = response.json.accessToken;
    console.log("token length=" + vars.access_token.length);
  }
```

Aturan:

- **`console.log(...)`** diarahkan ke panel Log UATron.
- Kalau script `throw`, itu ditampilkan sebagai **error eksekusi** — tapi
  verdict tetap manusia. Tidak ada assertion otomatis.
- **Sandboxed** — mencoba `require('fs')`, `fetch(...)`, atau akses global
  Node.js akan gagal.

### 10. Cheat sheet do & don't

**DO**

- Pakai block-style untuk semua array/map.
- Simpan token & data runtime di `vars`; deklarasikan `sensitive: true` untuk
  yang perlu di-mask.
- Susun URL penuh di tiap test (`${global.base_url}/path`).
- Pakai `${os.X}` untuk kredensial yang **tidak boleh** menyentuh file apa
  pun — bahkan cache.
- Beri `id` unik yang stabil (mis. `TC-A01`) — dipakai di report/export.

**DON'T**

- Jangan pakai flow style `[..]` / `{..}` inline.
- Jangan taruh logika di `${...}` — dia cuma lookup.
- Jangan berharap `vars` dari chain A muncul di chain B — chain terisolasi.
- Jangan taruh kredensial di `default:` global — pakai `sensitive: true` +
  isi via UI, atau pakai `${os.X}`.
- Jangan panggil `fetch` / `fs` di script — sandbox akan menolaknya.

Contoh lengkap yang menutup mayoritas pola ada di
[`docs/uat.yml`](docs/uat.yml).

---

## Environment & cache

- Environment `default` selalu otomatis ada (nilai = `default` dari yaml).
- Tambah environment → form muncul berisi semua `global`, prefill dari yaml,
  tinggal ubah (mis. `base_url` jadi URL prod, `admin_password` jadi kredensial
  prod).
- Semua environment bisa di-rename (termasuk `default`) — cache di-key by
  **id internal stabil**, jadi rename tak memindahkan file dan state tetap
  jalan.
- Cache disimpan sebagai **file tersembunyi** di sebelah `uat.yml` (di Windows:
  atribut `hidden`), dan otomatis di-append ke `.gitignore`.
- Cache berisi: nilai `global` per environment (termasuk `sensitive` plaintext),
  `vars` runtime tiap chain, Hasil aktual terakhir, verdict + catatan.
- **Rahasianya aman dari Git**, tapi bukan dari akses filesystem lokal.
  Jangan menaruh laptop tanpa full-disk encryption untuk pakai kredensial
  produksi.

---

## Verdict (penilaian manusia)

- Selector per test: **Pass / Failed / Skip**. Kosong = belum dinilai.
- Tiap verdict boleh membawa catatan (mis. alasan Failed).
- Progress bar ber-segmen warna:
  - 🟢 hijau = Pass
  - 🔴 merah = Failed
  - ⚪ abu = Skip
  - kosong = belum dinilai
- Error eksekusi (request timeout, command tak ketemu, script throw) tampil
  jelas di panel, tapi verdict tetap manusia — bahkan sebuah error bisa saja
  di-Pass kalau memang ekspektasinya begitu.

---

## Export

**File → Export** → dialog akan menanyakan **apakah kredensial di-redact**.

- Kalau **Ya**, semua nilai `sensitive: true` disamarkan (mis. `********`).
- Kalau **Tidak**, nilai plaintext ikut. Hanya lakukan ini untuk audiens
  internal & jalur transport aman.
- Kolom Status di export = verdict Pass/Failed/Skip + catatan.
- Format PDF/Word menyusul — saat ini export Markdown/HTML.

---

## Validasi lokal

Sertakan script Node.js untuk memvalidasi `uat.yml` tanpa membuka aplikasi
(berguna di CI / pre-commit). File-nya ada di
[`docs/skill/validate-uat.js`](docs/skill/validate-uat.js) — salin ke project
Anda (mis. `scripts/validate-uat.js`).

```powershell
# Instal parser YAML sekali saja
npm install --save-dev js-yaml

# Jalankan
node scripts/validate-uat.js path\to\uat.yml
```

Yang divalidasi:

- Top-level wajib (`version`, `name`, `chains`).
- Block-style only (flow `[..]` / `{..}` ditolak).
- Tiap test punya `id`, `name`, `mode`, dan blok mode yang sesuai.
- `${global.x}` / `${params.x}` / `${vars.x}` / `${os.x}` / `${env.name}`
  merujuk ke sesuatu yang dideklarasikan (kecuali `vars` — memang boleh dibikin
  script) dan `${os.x}` sebenarnya lookup env OS.
- `type: select` punya `options`.
- Duplikasi `id` di antar-test.

Detail flag & integrasi CI: [`docs/skill/README.md`](docs/skill/README.md).

---

## SKILL.md untuk proyek Anda

Kalau tim Anda memakai AI assistant (Claude Code / Copilot / dll.) untuk
membantu menulis `uat.yml`, salin file
**[`docs/skill/SKILL.md`](docs/skill/SKILL.md)** ke root project Anda dengan
nama `SKILL.md`. File itu berisi ringkasan aturan skema, contoh yang siap
disalin, dan daftar pantangan — supaya AI menghasilkan yaml yang sesuai
konvensi UATron sejak awal.

AI yang mendukung skill discovery akan otomatis memuatnya saat kamu meminta
"buatkan uat.yml untuk endpoint login".

Skill ini juga menangani **project kosong**: kalau di repo Anda belum ada
`uat.yml` sama sekali, `SKILL.md` berisi skeleton minimum yang siap di-scaffold
AI setelah Anda mengonfirmasi endpoint / command apa yang mau dites. Anda tidak
perlu menyiapkan file kosong dulu.

> **Ringkasan copy-paste ke project Anda:**
> - `docs/skill/SKILL.md` → `<project>/SKILL.md`
> - `docs/skill/validate-uat.js` → `<project>/scripts/validate-uat.js`

---

## Untuk kontributor (dev)

Prasyarat:

- Go ≥ 1.22
- Node.js ≥ 20
- [Wails v3 CLI](https://v3alpha.wails.io/)

```powershell
# Hot reload dev
wails3 dev

# Build produksi
wails3 build
```

Struktur folder:

```
uatron/
  main.go                     # entry point
  app.go                      # binding Wails ↔ frontend
  internal/
    model/                    # tipe domain
    yamlstore/                # AST goccy — round-trip komentar
    templating/               # resolver ${...}
    script/                   # goja runner
    exec/                     # executor http + command
    engine/                   # orkestrasi run
    environment/              # profil environment + cache
    ...
  frontend/                   # UI (Wails webview + Tailwind)
  docs/                       # plan.md, steps.md, uat.yml contoh
  scripts/                    # validator + utilitas
```

Baca [`docs/plan.md`](docs/plan.md) untuk spesifikasi fitur lengkap dan
[`docs/steps.md`](docs/steps.md) untuk urutan pengembangan.

---

## Troubleshooting

**"YAML rusak: flow style not allowed"** — Ada `[..]` atau `{..}` inline di
yaml. Konversi ke block style (satu item per baris dengan `-`, satu key per
baris tanpa `{}`).

**"Command tidak ditemukan"** — Path executable salah. Coba:
- absolute path (`C:\tools\seed.exe`)
- relatif dengan `.\` (`.\seed.exe`) dan set `cwd` yang benar
- pakai `cmd.exe /C <builtin>` untuk built-in shell

**Script goja hang** — Kemungkinan loop tak berhenti. UATron akan meng-interrupt
timeout, tapi cek `while (...)` dan `for (...)` yang lupa kondisi keluar.

**`${vars.foo}` menghasilkan string `"undefined"`** — `vars.foo` belum di-set
sebelum test ini jalan. Cek urutan test dalam chain, atau tambahkan `pre_script`
default.

**Nilai `sensitive` hilang setelah pindah komputer** — Betul: cache tersembunyi
tidak ikut Git (memang gitignored). Isi ulang lewat UI Environment.

**Windows: file cache tidak terlihat di Explorer** — Aktifkan "Hidden items"
di tab View. File cache sengaja hidden agar tidak dianggap bagian project.

---

## Lisensi

Lihat file [`LICENSE`](LICENSE) di root repo.
