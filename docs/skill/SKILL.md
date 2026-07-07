---
name: uatron-yaml
description: |
  Authoritative reference for authoring `uat.yml` files consumed by UATron
  (a desktop UAT orchestration app). Use this skill WHENEVER the user asks
  to create, edit, review, or debug a `uat.yml` — or mentions UATron, a
  UAT chain that mixes shell commands with HTTP calls, or a scenario that
  ends with a manual Pass/Failed/Skip verdict. Trigger even if the user
  only asks to "add an endpoint test to our UAT" or "tambahkan test ke
  uat.yml". Do NOT answer from memory of general YAML API-test tools
  (Postman collections, Bruno, atest, Tavern) — UATron's schema is
  different: block-style only, no assertions, four-scope variables, JS
  sandbox scripts, and human verdicts.
---

# SKILL — Menulis `uat.yml` untuk UATron

> **Copy file ini ke root repo yang berisi `uat.yml`** supaya AI assistant
> mengikuti aturan skema UATron sejak awal.

UATron menjalankan skenario UAT yang mencampur **HTTP calls** dan **shell
commands**. Definisi disimpan di `uat.yml`. Tester **menilai sendiri** hasilnya
(Pass / Failed / Skip). Tidak ada assertion otomatis.

Ikuti aturan di bawah persis. Kalau ragu, tanyakan.

---

## 0. Kalau `uat.yml` belum ada di project

Sering kali file ini di-copy ke project yang **belum punya** `uat.yml`. Kalau
user meminta bantuan menulis test UAT tapi file belum ada:

1. **Konfirmasi dulu** — apa yang mau dites (endpoint apa? command apa?),
   apakah butuh chain berbeda (mis. "auth + billing"), dan kredensial /
   `base_url` mana yang bakal dipakai. Jangan asal ngarang skenario.
2. **Buat file `uat.yml` di root repo** (sejajar dengan `SKILL.md`), bukan di
   subfolder — UATron mengharapkan satu file definisi per project.
3. **Mulai dari skeleton minimum** di bawah, lalu isi sesuai jawaban user.
   Jangan langsung tuang 5 chain — mulai kecil, tambah bertahap.

### Skeleton minimum (drop-in)

```yaml
version: "1"
name: "<Nama proyek UAT>"

config:
  http:
    timeout: 30s
  global:
    base_url:
      type: text
      default: "https://api-staging.example.com"
      description: "Base URL API target"

chains:
  - name: "<Nama chain pertama>"
    tests:
      - id: TC-001
        name: "<Judul test pertama>"
        module: "smoke"
        description: |
          <Deskripsi singkat untuk tester.>
        expected: |
          <Kriteria yang bakal dilihat tester untuk menilai Pass.>
        mode: http
        http:
          method: GET
          url: "${global.base_url}/health"
```

Skeleton ini sudah valid untuk validator (`node scripts/validate-uat.js
uat.yml`). Tambahkan chain / test / `global` lain setelah user
mengonfirmasi kebutuhannya.

### Kalau project belum punya validator juga

Sarankan user menyalin `docs/skill/validate-uat.js` dari repo UATron ke
`scripts/validate-uat.js` di project mereka, lalu menjalankan
`npm install --save-dev js-yaml`. Ini opsional — validator resmi dijalankan
aplikasi UATron sendiri saat file dibuka.

### Kalau user meminta test tapi belum ada endpoint / command konkret

Jangan bikin placeholder yang terlihat "seperti nyata" (`https://example.com/users`).
Tanya dulu endpoint konkretnya, atau tulis TODO eksplisit di `description:` dan
`url:` supaya tester tak salah kira sudah selesai.

---

## 1. Aturan yang tidak boleh dilanggar

1. **Block-style only.** JANGAN gunakan flow YAML (`[..]`, `{..}` inline).
   Parser AST UATron akan menolaknya dan komentar bisa hilang.
2. **Tidak ada assertion.** Jangan tambah field seperti `assert:`, `expect:`,
   `checks:`. `expected:` di UATron adalah **teks acuan untuk tester manusia**,
   bukan predikat.
3. **`${...}` = lookup saja.** Bukan template engine. Tidak ada `{{ if }}`,
   fungsi, filter, atau operator. Logika ditaruh di `pre_script`/`post_script`
   (JavaScript sandbox), hasilnya disimpan ke `vars`, lalu direferensikan
   `${vars.x}`.
4. **Chain terisolasi.** `vars` di chain A tidak terlihat di chain B. Kalau
   dua urutan test saling berbagi runtime, mereka **harus satu chain**.
5. **Environment & verdict TIDAK di yaml.** Environment (staging/prod) dan
   Pass/Failed/Skip hidup di sisi aplikasi. `uat.yml` cuma memuat definisi.
6. **Nilai `sensitive` tidak boleh di `default:`.** Deklarasikan dengan
   `sensitive: true`, biarkan `default: ""`, tester mengisi via UI. Atau pakai
   `${os.X}` untuk env var OS.
7. **Field `os` ≠ `env`.** `${os.X}` = OS env var (mis. `%DATABASE_URL%`).
   `${env.name}` = nama Environment profil aktif. Keduanya tak berhubungan.
8. **Path Windows.** Executable relatif prefix `.\`; backslash di string
   YAML tulis `\\` (double).

---

## 2. Skema top-level

```yaml
version: "1"                       # wajib, string "1"
name: "Nama proyek UAT"            # wajib

config:
  http:
    timeout: 30s                   # opsional; default 30s
  global:                          # deklarasi input se-yaml (lihat §3)
    <nama_input>:
      type: text|password|select|boolean|number
      # ...

chains:                            # wajib, minimal satu chain
  - name: "..."
    params: {}                     # opsional
    vars: {}                       # opsional
    tests:
      - id: TC-XXX
        # ... (lihat §4/§5)
```

**Field wajib**: `version`, `name`, `chains` (minimal 1), tiap chain punya
`name` dan `tests` (minimal 1), tiap test punya `id`, `name`, `mode`, dan blok
`http`/`command` sesuai mode.

---

## 3. Deklarasi input (`global`, chain `params`, test `params`)

Skema sama untuk ketiganya. Semua field selain `type` opsional.

```yaml
<nama>:
  type: text | password | select | boolean | number
  default: <nilai_default>          # untuk text/number/boolean/select
  description: "Penjelasan singkat"
  sensitive: true                   # opsional; true = di-mask di UI
  options:                          # WAJIB kalau type: select; block-style
    - "opsi 1"
    - "opsi 2"
  required: true                    # opsional; sering di chain params
```

Aturan tipe:

| `type` | Kontrol UI | Nilai hasil interpolasi (token utuh) |
| --- | --- | --- |
| `text` | text input | string |
| `password` | password input (masked) | string (implisit `sensitive: true`) |
| `select` | dropdown | string (dari `options`) |
| `boolean` | toggle | boolean |
| `number` | number input | number |

**Namespace params**: chain params & test params share `${params.x}`. Scope
terdekat menang — test param dengan nama sama akan menutup chain param.

---

## 4. Test mode `http`

```yaml
- id: TC-A01                         # WAJIB; unik dalam file
  name: "Login admin"                # WAJIB
  module: "auth"                     # opsional; grouping
  description: |                     # opsional
    Deskripsi panjang untuk dokumentasi tester.
  preconditions:                     # opsional; array string block-style
    - "Backend jalan di ${global.base_url}"
    - "Akun admin ada"
  steps:                             # opsional; langkah untuk tester
    - "Kirim POST"
    - "Baca token dari response"
  expected: |                        # opsional; ACUAN penilaian manual
    Response 200; response.json.accessToken terisi.
  params:                            # opsional; input override level test
    idem_key:
      type: text
      default: "auto"
  pre_script: |                      # opsional; JS sebelum interpolasi
    if (params.idem_key === "auto") {
      vars.idem_key = "req-" + Date.now();
    } else {
      vars.idem_key = params.idem_key;
    }
  mode: http                         # WAJIB
  http:                              # WAJIB kalau mode: http
    method: POST                     # GET|POST|PUT|PATCH|DELETE
    url: "${global.base_url}/v1/auth/login"
    headers:                         # opsional; block-style map
      Content-Type: "application/json"
      Idempotency-Key: "${vars.idem_key}"
    body:                            # opsional; object/array/string/number
      Email: "${global.admin_email}"
      Password: "${global.admin_password}"
  post_script: |                     # opsional; JS setelah capture
    if (response.status === 200 && response.json) {
      vars.access_token = response.json.accessToken;
      vars.refresh_token = response.json.refreshToken;
    }
```

Konteks `post_script` mode `http`:

```js
response = {
  status: 200,                       // number
  headers: { "Content-Type": "application/json", ... },
  body: "raw string body",
  json: { /* object hasil parse JSON, atau null kalau bukan JSON */ },
  duration_ms: 42                    // number
}
```

---

## 5. Test mode `command`

```yaml
- id: TC-P01
  name: "Seed produk contoh"
  module: "infra"
  description: "Menambahkan row produk untuk diuji."
  expected: |
    exit_code == 0; stdout memuat baris "seeded product <id>".
  mode: command                      # WAJIB
  command:                           # WAJIB kalau mode: command
    exec: ".\\seed.exe"              # WAJIB; path executable
    args:                            # opsional; array string block-style
      - "product"
      - "--name=UAT"
    cwd: ".\\scripts"                # opsional; working directory
    env:                             # opsional; env var TAMBAHAN untuk proses
      DATABASE_URL: "${os.DATABASE_URL}"
    stdin: |                         # opsional; input untuk stdin
      payload
  post_script: |
    if (result.exit_code === 0) {
      var m = result.stdout.match(/seeded product (\S+)/);
      if (m) vars.product_id = m[1];
    }
```

Konteks `post_script` mode `command`:

```js
result = {
  exit_code: 0,                      // number
  stdout: "output ...",              // string
  stderr: "",                        // string
  duration_ms: 123                   // number
}
```

Windows tips:

- Untuk built-in `cmd.exe`: `exec: "cmd.exe"`, `args: ["/C", "dir"]`.
- Untuk PowerShell: `exec: "powershell.exe"`, `args: ["-NoProfile", "-Command", "..."]`.
- Path pakai `\\` (double backslash) di string YAML.

---

## 6. Model variabel & scoping

```
global   ← environment aktif memasok nilai; read-only di script
params   ← chain params + test params (test menimpa chain); read-only
vars     ← state runtime per-chain, read-write via script
os       ← OS env var (mis. %DATABASE_URL%); read-only
env.name ← nama environment aktif (mis. "prod"); read-only
```

Aturan:

- **Chain isolation** — `vars` chain A tak terlihat di chain B.
- **Reset `vars`** — run per-chain me-reset, run per-test tidak.
- **`config.http.timeout`** dan URL awal di-resolve dini — di sana **hanya
  boleh** `${global.x}`, `${os.x}`, `${env.name}`. Referensi `${vars.x}` di
  sana akan ditolak lint.

---

## 7. Templating `${...}`

**Cuma lookup.** Boleh di semua field string: `url`, header key/value, body
string, `exec`, `args`, `cwd`, `env`, `stdin`, dan (dalam string body) juga
di dalam yaml scalar.

**Typed interpolation.** Kalau nilai satu token `${...}` utuh (tidak nempel
teks), tipe hasil ikut deklarasi:

```yaml
params:
  amount: { type: number, default: 50000 }    # ← untuk contoh, jangan ditiru flow-style
  # BENAR block-style:
  # amount:
  #   type: number
  #   default: 50000

body:
  amount: "${params.amount}"    # → 50000 (angka)
  amount_str: "IDR-${params.amount}"   # → "IDR-50000" (string)
  active: "${params.enabled}"   # → true/false (kalau type: boolean)
```

Escape literal `${` → `$${`.

**Yang dilarang di `${...}`**: operator (`+`, `?:`), fungsi (`upper()`), dot
navigation ke deep object (`${response.json.x}` — ini konteks script, bukan
templating). Kalau butuh, hitung di `pre_script`, taruh ke `vars`.

---

## 8. Scripting (`pre_script` / `post_script`)

Bahasa: **JavaScript** (goja engine, sandbox). **Tidak ada** akses filesystem,
network, `require`, `import`. Timeout interrupt aktif.

```yaml
pre_script: |
  # Konteks: vars (rw), params (r), global (r), os (r).
  # Tujuan: siapkan vars sebelum interpolasi.
  vars.idem_key = "pay-" + Date.now();
  vars.risk = params.amount > 100000 ? "high" : "normal";

post_script: |
  # Sama seperti pre_script plus response (http) atau result (command).
  # Tujuan: extract nilai ke vars untuk test berikutnya.
  if (response.status === 200) {
    vars.access_token = response.json.accessToken;
    console.log("token length=" + vars.access_token.length);
  } else {
    console.log("login gagal status=" + response.status);
  }
```

Aturan:

- **`console.log(...)`** → panel Log UATron (bukan validator).
- **`throw`** → error eksekusi (tampil di UI), tapi **verdict tetap manusia**.
  Jangan gunakan throw sebagai "assert fail".
- **Tidak boleh**: `require('fs')`, `fetch(...)`, `process.env`, top-level
  `await`, `import`.
- Aman: `JSON.parse` / `stringify`, `Date`, `Math`, regex, template string,
  destructuring, arrow function.

---

## 9. Contoh lengkap (drop-in template)

```yaml
version: "1"
name: "Payment Service UAT"

config:
  http:
    timeout: 30s
  global:
    base_url:
      type: text
      default: "https://api-staging.example.com"
      description: "Base URL API target"
    admin_email:
      type: text
      default: "admin@example.com"
    admin_password:
      type: password
      sensitive: true
      default: ""
      description: "Password admin — diisi via UI"

chains:
  - name: "Auth & profil"
    tests:
      - id: TC-A01
        name: "Login admin"
        module: "auth"
        description: |
          Login lewat POST /v1/auth/login. Simpan token ke vars supaya
          test berikutnya bisa memakainya.
        preconditions:
          - "Backend jalan di ${global.base_url}"
        steps:
          - "Kirim POST dengan email + password"
          - "Baca accessToken dari response"
        expected: |
          Response 200; response.json memuat accessToken;
          vars.access_token terisi.
        mode: http
        http:
          method: POST
          url: "${global.base_url}/v1/auth/login"
          headers:
            Content-Type: "application/json"
          body:
            Email: "${global.admin_email}"
            Password: "${global.admin_password}"
        post_script: |
          if (response.status === 200 && response.json) {
            vars.access_token = response.json.accessToken;
          }

      - id: TC-A02
        name: "Ambil profil (Me)"
        module: "auth"
        description: "GET /v1/auth/me pakai Bearer token."
        preconditions:
          - "TC-A01 sukses (vars.access_token terisi)"
        expected: "Response 200; email = ${global.admin_email}."
        mode: http
        http:
          method: GET
          url: "${global.base_url}/v1/auth/me"
          headers:
            Authorization: "Bearer ${vars.access_token}"

  - name: "Cek DB"
    tests:
      - id: TC-D01
        name: "Ping database"
        module: "infra"
        description: "Ping DB lewat psql `SELECT 1`."
        expected: "exit_code == 0; stdout memuat '1 row'."
        mode: command
        command:
          exec: "psql.exe"
          args:
            - "-c"
            - "SELECT 1;"
          env:
            PGURL: "${os.DATABASE_URL}"
```

---

## 10. Checklist review sebelum menyerahkan yaml

- [ ] Tidak ada `[..]` atau `{..}` inline (flow style).
- [ ] Tiap test punya `id` unik, `name`, `mode`, dan blok mode.
- [ ] Semua `${global.x}` merujuk ke `config.global.x` yang terdeklarasi.
- [ ] Semua `${params.x}` merujuk ke chain/test params yang terdeklarasi.
- [ ] `type: select` punya `options` (block-style).
- [ ] `type: password` **tidak** membawa `default` berisi rahasia.
- [ ] Tidak ada logika di `${...}` — kalau ada, pindahkan ke script + `vars`.
- [ ] Chain yang saling butuh runtime = **satu chain**, bukan dua.
- [ ] `expected:` bermakna untuk tester (bukan predikat programatik).
- [ ] Script tidak memanggil `fetch` / `require` / `fs`.
- [ ] Path Windows pakai `\\` (double backslash) di string YAML.

---

## 11. Anti-pola yang sering muncul

**❌ Menganggap `${...}` bisa ekspresi**

```yaml
url: "${global.base_url}/users/${params.id + 1}"   # SALAH — no operators
```

**✅ Hitung di pre_script**

```yaml
pre_script: |
  vars.next_id = params.id + 1;
http:
  url: "${global.base_url}/users/${vars.next_id}"
```

---

**❌ Pakai flow style karena "lebih pendek"**

```yaml
args: ["-c", "SELECT 1;"]
headers: { Authorization: "Bearer ${vars.token}" }
```

**✅ Block style**

```yaml
args:
  - "-c"
  - "SELECT 1;"
headers:
  Authorization: "Bearer ${vars.token}"
```

---

**❌ Membagi runtime antar chain**

```yaml
chains:
  - name: "Setup"
    tests:
      - id: TC-01   # bikin vars.token
        # ...
  - name: "Pakai token"
    tests:
      - id: TC-02
        http:
          headers:
            Authorization: "Bearer ${vars.token}"   # SALAH — chain B tak lihat vars chain A
```

**✅ Satu chain kalau ada dependensi runtime**

```yaml
chains:
  - name: "Setup + pakai token"
    tests:
      - id: TC-01
        # ...
      - id: TC-02
        http:
          headers:
            Authorization: "Bearer ${vars.token}"
```

---

**❌ Assertion terselubung lewat throw**

```yaml
post_script: |
  if (response.status !== 200) throw new Error("login failed");   # tester tetap yang menilai
```

**✅ Biarkan hasil aktual tampil apa adanya, biarkan verdict manusia**

```yaml
post_script: |
  if (response.status === 200) {
    vars.access_token = response.json.accessToken;
  } else {
    console.log("login gagal, status=" + response.status);
  }
```

---

**❌ Kredensial di `default:`**

```yaml
admin_password:
  type: password
  default: "P@ssw0rd123"          # BOCOR ke Git
```

**✅ Sensitive + isi di UI, atau ambil dari OS**

```yaml
admin_password:
  type: password
  sensitive: true
  default: ""
  description: "Diisi via UI, tersimpan di cache env yang gitignored"
```

---

## 12. Ketika ragu

- Kalau user minta "add assertion", terjemahkan jadi field `expected:` (teks
  untuk tester) — **bukan** field baru.
- Kalau user minta share token antar chain, tanyakan apakah dua chain itu
  sebenarnya satu skenario yang dipecah — sarankan gabungkan.
- Kalau user meminta HTTP mock/stub, sarankan menaruh mock server di command
  test (mode `command`) sebelum test HTTP, atau setup di luar UATron.
- Kalau tidak yakin nama field, cek README bagian "Menulis uat.yml" atau
  `docs/plan.md` — itu source of truth.
