# UATron — Rencana Fitur

Aplikasi desktop (Wails) untuk **UAT orchestration**: menjalankan skenario acceptance
test yang mencampur perintah shell (`command`) dan panggilan HTTP (`http`) dalam satu
alur, lalu **tester menilai sendiri** hasilnya (Pass / Failed / Skip) — persis semangat
dokumen UAT.

Pembeda dari API tester biasa (atest, Tavern, Bruno, dll): **satu skenario merangkai
command + http sekaligus, dengan GUI desktop dan verdict manusia** — mis.
`run migration (command)` → `login (http)` → `cek DB (command)` → `verify (http)`.

---

## Daftar isi

1. Konsep & terminologi
2. Struktur `uat.yml`
3. Model variabel & scoping
4. Environment
5. Templating `${...}`
6. Scripting (goja)
7. Verdict (penilaian manusia)
8. Siklus eksekusi
9. Mode test: `http` & `command`
10. Snippet
11. Antarmuka (Build & Run)
12. Penyimpanan & autosave
13. Export
14. Alur New / Open
15. Stack teknis & keputusan arsitektur
16. Roadmap (ditunda)

---

## 1. Konsep & terminologi

- **Mode aplikasi** — dua layar: **Build** (menyusun definisi) dan **Run** (eksekusi &
  penilaian).
- **Chain** — satu skenario mandiri berisi urutan test. **Terisolasi**: punya variabel
  runtime sendiri, tidak melihat runtime chain lain.
- **Test** — satu langkah dalam chain, bermode `http` atau `command`.
- **Definisi** — isi `uat.yml` (dokumentasi + bagian mesin). Sama untuk semua environment.
- **Environment** — profil bernama (mis. `default`, `prod`) berisi nilai untuk input
  `global`. **Hidup di aplikasi, bukan di `uat.yml`.** Tiap environment punya cache sendiri.
- **Verdict** — penilaian manusia per test: **Pass / Failed / Skip** (kosong = belum
  dinilai). Menggantikan assertion otomatis.
- **Run record** — hasil eksekusi + verdict, disimpan di cache environment, bukan menimpa
  definisi.

---

## 2. Struktur `uat.yml`

Definisi murni: dokumentasi UAT + bagian mesin. **Tidak** memuat environment maupun
assertion. Wajib **block style** (hindari `[..]`/`{..}` inline) agar komentar aman saat
diedit lewat Builder (§15).

```yaml
version: "1"
name: "Payment Service UAT"

config:
  http:
    timeout: 30s            # pengaturan level-app (batas waktu request)
  global:                   # deklarasi input se-yaml; NILAI dipasok environment/UI
    base_url:
      type: text
      default: "https://api-staging.example.com"   # jadi prefill environment baru
      description: "Base URL API target"
    admin_password:
      type: password
      default: ""
      sensitive: true

chains:
  - name: "Setup data & verifikasi"

    params:                 # input per-chain, diisi user sebelum run (§3)
      order_id:
        type: text
        description: "ID order yang mau dites"
        required: true

    vars:                   # deklarasi OPSIONAL — dokumentasi & masking saja
      product_id:
        description: "ID produk hasil seed, diisi post_script TC-011"

    tests:
      - id: TC-011
        name: "Seed produk contoh"
        module: "Infra"
        description: "Menambahkan produk untuk diuji."
        preconditions:
          - "Migrasi sudah dijalankan"
        steps:
          - "Jalankan ./seed product"
        expected: "Exit 0; product_id tercetak di stdout."   # acuan tester menilai
        mode: command
        command:
          exec: "./seed"
          args:
            - "product"
          cwd: "./scripts"
          env:
            DATABASE_URL: "${os.DATABASE_URL}"
        post_script: |
          vars.product_id = result.stdout.trim();

      - id: TC-012
        name: "Buat pembayaran"
        module: "Payment"
        description: "Membuat pembayaran untuk produk hasil seed."
        steps:
          - "POST /payments dengan product_id dan nominal"
        expected: "Response 201, status=pending."
        mode: http
        params:               # input per-test, bisa ditimpa dari UI
          amount:
            type: number
            default: 50000
            description: "Nominal (IDR)"
        pre_script: |
          vars.idem_key = "pay-" + Date.now();
        http:
          method: POST
          url: "${global.base_url}/payments"
          headers:
            Content-Type: "application/json"
            Idempotency-Key: "${vars.idem_key}"
          body:
            product_id: "${vars.product_id}"
            amount: "${params.amount}"
        post_script: |
          vars.payment_id = response.json.id;
```

Field manusia (`description`, `preconditions`, `steps`, `expected`) mengisi tampilan
dokumen; `expected` juga jadi **acuan tester** saat memberi verdict (§7). Bagian mesin
(`http`/`command`) menghasilkan **Hasil aktual**. Tidak ada `base_url`/header default di
`config.http` — `base_url` adalah input `global`, dan tiap test http menyusun `url`
penuh sendiri.

---

## 3. Model variabel & scoping

Empat lapis, tujuannya beda-beda:

**`global`** — input se-yaml. Deklarasi: `type`, `default`, `description`, `sensitive`.
**Nilainya dipasok environment aktif** (§4); yang `sensitive` diisi di UI. Referensi
`${global.x}`. Tidak bisa ditulis script.

**`params`** — input yang diisi user, di dua scope:
- **chain params** (`chains[].params`) — diisi sebelum menjalankan chain (mis. "order id
  mana yang dites", password chain).
- **test params** (`tests[].params`) — punya default, bisa ditimpa saat run test.

Berbagi namespace `${params.x}` dengan **scope terdekat menang** (param test menimpa
param chain jika namanya sama). Read-only saat run.

**`vars`** — state runtime **per-chain**, mutable, ditulis script (`vars.token = ...`).
Boleh membuat key baru tanpa dideklarasi. Deklarasi di yaml opsional (dokumentasi +
`sensitive`). Referensi `${vars.x}`.

**`os`** — environment variable **sistem operasi** (seperti `$DATABASE_URL` di terminal).
Referensi `${os.X}`. Untuk rahasia agar tak tersimpan di file mana pun. Dinamai `os`
(bukan `env`) supaya tidak bentrok dengan fitur Environment (§4) — keduanya tidak
berhubungan.

Plus built-in **`${env.name}`** = nama environment aktif (mis. `--env ${env.name}`).

**Isolasi chain.** Tiap chain punya `vars` sendiri; `global` dibagi tapi read-only.
**Tidak ada handoff runtime antar-chain** — kalau dua urutan test saling butuh output
runtime, mereka harus jadi **satu chain**.

**Reset.** Run satu test memakai `vars` sesi saat ini. Run chain me-reset `vars` chain
itu lalu jalan dari atas. Run all me-reset semua. Ada juga **Run from here**.

### Tipe input (form control)

Dipakai `global` dan `params`. `type` menentukan kontrol form **dan** validasi, serta
tipe hasil interpolasi (§5): `text`, `password` (implisit `sensitive`), `select` (butuh
`options`), `boolean`, `number`.

---

## 4. Environment

**Murni fitur aplikasi — tidak ada di `uat.yml`.** Environment adalah kumpulan **nilai**
bernama untuk input `global`. `uat.yml` hanya mendeklarasikan globalnya (key/type/
default/description); environment yang mengisi nilainya.

- **Baseline `default`** — otomatis ada, mantulkan `default` dari yaml apa adanya.
- **Tambah environment** → app memunculkan form berisi semua `global`, **sudah terisi
  default** dari yaml, tinggal diubah (mis. `base_url` jadi URL prod). Nilai `sensitive`
  diisi di UI dan disimpan di **cache environment** yang gitignored (§12), tidak di yaml.
- **Rename bebas** — semua environment bisa di-rename, termasuk `default` (itu cuma nama
  awal). Nama harus unik. Karena cache di-key by **id internal yang stabil** (bukan nama),
  rename tidak menyentuh file apa pun — **state jalan terus**.
- **Selalu ada minimal satu** — kalau semua dihapus, app membuat ulang baseline `default`.
- `${global.x}` selalu resolve ke nilai environment aktif; `${env.name}` = namanya.
- Environment aktif dipilih di **top bar**. Tiap environment punya **cache run terpisah**,
  jadi hasil, token, dan nilai sensitif tiap environment tidak tercampur.
- **Global baru** ditambah di yaml belakangan → app menandai environment yang belum punya
  nilainya untuk diisi (sementara pakai default).

> Catatan implementasi: cache di-key by id stabil membuat rename "gratis". Konsekuensinya
> nama file cache tidak terbaca (mis. `.payment.a1b2.uatrun`); untuk file tersembunyi ini
> dianggap sepadan. Alternatif "nama file terbaca" berarti rename memindahkan file.

---

## 5. Templating `${...}`

**Lookup saja, bukan logika.** Ambil nilai dari `global` / `params` / `vars` / `os`
(plus built-in `${env.name}`). Logika (hitung, format, signature) ditaruh di script,
hasilnya ke `vars`, lalu direferensikan `${vars.x}`.

- Berlaku di **semua field string**: `url`, `path`, header, body, `exec`, `args`, `cwd`,
  `env`, `stdin`.
- **Typed interpolation**: kalau nilai satu token `${...}` utuh, tipe hasil ikut tipe
  deklarasinya — `number` → angka, `boolean` → boolean, lainnya → string. Kalau menyempil
  di tengah string → string.
- Escape literal: `$${`.
- `config.http`/`base_url` di-resolve paling awal → hanya boleh `${global.x}`, `${os.x}`,
  `${env.name}`. Ditegakkan lewat lint.

---

## 6. Scripting (goja)

Bahasa: **JavaScript embedded (goja)**. Dua kait per test, keduanya opsional:

- `pre_script` — sebelum interpolasi (langkah 2, §8). Menyiapkan `vars`.
- `post_script` — setelah capture (langkah 6). **Extract nilai ke `vars`** untuk dipakai
  test berikutnya. Bukan penentu lolos/gagal (itu verdict manusia, §7).

Konteks:

- `pre_script` (dua mode): `vars` (baca-tulis), `params` (baca), `global` (baca),
  `os` (baca).
- `post_script` **http**: tambah `response = { status, headers, body, json, duration_ms }`.
- `post_script` **command**: tambah `result = { exit_code, stdout, stderr, duration_ms }`.

goja JS murni-Go → **ke-sandbox** (tanpa akses fs/network), diberi **timeout interrupt**.
`console.log` diarahkan ke panel Log. Kalau script `throw`, itu ditampilkan sebagai error
eksekusi (bukan verdict) — tester tetap yang menilai.

---

## 7. Verdict (penilaian manusia)

**Tidak ada assertion otomatis.** Run hanya **mengeksekusi dan menampilkan hasil mentah**;
**tester** yang memutuskan.

- Verdict per test: **Pass / Failed / Skip**. Selector kosong = **belum dinilai**.
- `expected` (field manusia) jadi **acuan** menilai — bandingkan dengan Hasil aktual.
- Tiap verdict bisa membawa **catatan** (mis. alasan Failed). Verdict + catatan + siapa +
  kapan → run record.
- **Hasil aktual ditampilkan cukup detail** untuk dinilai: HTTP status + response body,
  atau exit code + stdout/stderr — expandable. Panel Log (§11) membantu.
- Error eksekusi (request gagal, command tak ketemu, script `throw`) ditampilkan jelas,
  tapi verdict tetap manusia.
- **Tanpa state "nunggu review" khusus** — selector yang belum dipilih + progress bar
  sudah cukup menandai mana yang belum dinilai.
- **Progress bar ber-segmen warna** (hijau Pass / merah Failed / abu Skip / kosong belum
  dinilai): satu bar overall + bar mini per chain. Sekali lirik terlihat berapa yang sudah
  dinilai sekaligus ringkasan hasilnya.

---

## 8. Siklus eksekusi (per test)

1. **Resolve params** — default ditimpa override UI.
2. **pre_script** (goja) — siapkan `vars`.
3. **Interpolasi `${...}`** ke seluruh spec http/command.
4. **Eksekusi** — kirim request / jalankan command.
5. **Capture** — `response` / `result`.
6. **post_script** (goja) — extract nilai ke `vars`.
7. **Tampilkan Hasil aktual** — lalu **verdict manusia** (langkah terpisah, kapan saja).

**Sifat run:** **sekuensial** (wajib — `vars` mengalir, urutan penting). Run all
menjalankan semua berurutan lalu di-review. Level tombol: **per-test**, **per-chain**,
**Run all**, **Run from here**.

---

## 9. Mode test: `http` & `command`

**`http`** — `method`, `url` (penuh, disusun dengan `${global.base_url}`), `headers`,
`body`. Tiap test membawa header sendiri.

**`command`** — `exec`, `args[]`, `cwd`, `env`, `stdin`. stdout/stderr/exit code masuk ke
`result` untuk `post_script`, ditampilkan untuk dinilai, dan di-stream ke panel Log.

(Untuk sekarang dua mode. Mode `manual` menyusul — §16.)

---

## 10. Snippet

**Scaffold, bukan linked.** Snippet = definisi test yang bisa dipakai ulang; saat dipanggil
ia **disalin lalu lepas** menjadi test biasa. Bukan konsep runtime (executor tak tahu ada
snippet, tak ada `use:`/`with:`). Fitur **authoring**: pilih dari palette → test utuh muncul
→ diedit; sebaliknya "Save as snippet". Perbaikan snippet tidak mengubah test yang sudah
dibuat. Disimpan sebagai **library level-app** di userdata.

---

## 11. Antarmuka

Dua mode aplikasi di top bar: **Build** dan **Run**. Top bar juga memuat **selektor
environment** (§4).

> Prototipe visual interaktif: `uatron.html` (buka di browser — coba toggle Build/Run,
> Form/Command, Jalankan semua, dan beri verdict Pass/Failed/Skip).

### Build

Split **editor (kiri) — preview (kanan)**. Editor punya sub-toggle **Form / Code**:

- **Form** — visual, "tinggal pilih". **Mode-aware**: form `http` (Method/URL/Headers)
  beda dari `command` (Executable/Arguments/Env). Bisa tambah parameter/header/argument;
  tiap parameter punya pilihan **tipe** (text/password/select/boolean/number).
- **Code** — YAML mentah, syntax-highlighted. **Sinkron 2-arah** dengan Form lewat AST
  goccy (komentar terjaga).

Preview = dokumen ter-render yang bersih (bukan tampilan kertas). Klik card untuk lompat
mengedit test itu.

### Run

Layar eksekusi & penilaian:

- **Parameter chain** — form bertipe di atas tiap chain, diisi sebelum run (text, password
  + reveal, select, boolean toggle).
- Tombol run **per-test / per-chain / Run all / Run from here**.
- **Hasil aktual** yang terisi (expandable: response body / stdout penuh).
- **Selector verdict** per test: **Pass / Failed / Skip** (+ catatan). Kosong = belum
  dinilai.
- **Progress bar ber-segmen** (overall + per chain) — hijau/merah/abu/kosong.
- **Inspector variabel** (kanan) — grup `global` (nilai environment aktif), `vars` chain
  (live, label chain aktif menandai isolasi), `params`. Yang `sensitive` di-mask + reveal.
- **Panel Log** (bawah) — konsol men-stream realtime: request/response, stdout/stderr,
  `console.log` goja, `post_script → vars.*`. Bisa dibersihkan.

### Umum

- **Panel bisa di-resize** (editor↔preview, main↔vars, main↔log) via garis pemisah tipis
  (3px). Ukuran disimpan ke preferensi app.
- **Tema**: default terang penuh (background putih, aksen biru). Struktur token CSS siap
  untuk **switch tema** nanti (override satu blok `[data-theme="dark"]`).

---

## 12. Penyimpanan & autosave

Peran file yang terpisah:

- **`payment.yml`** — definisi. Git-tracked, block-style. Sama untuk semua environment;
  tidak memuat environment/nilai/verdict.
- **Cache environment** (satu per environment; **tersembunyi & gitignored**) — menyimpan,
  untuk environment itu: **nilai `global`** (termasuk `sensitive`, plaintext), **`vars`
  runtime** tiap chain, **Hasil aktual** terakhir, dan **verdict + catatan** tiap test.
  Ini yang bikin app bisa **resume** di kondisi terakhir saat dibuka lagi, dan bikin tiap
  environment terpisah. Di-key by id stabil (rename-safe, §4).
  - **Wajib hidden** (dotfile di Unix; atribut hidden lewat Go di Windows).
  - **Auto-`.gitignore`** — pola cache di-append ke `.gitignore` project saat pertama
    ditulis, agar rahasia & state lokal tak ikut ter-commit.
  - **Fallback**: kalau folder `.yml` read-only, cache pindah ke app-userdata di-key by
    path absolut.
- **Preferensi app** (userdata): recent files, ukuran window & panel, tema, library snippet.

**Autosave** ala Word: indikator dirty; autosave ke `.yml` (definisi) dan cache
environment (nilai, state, verdict). Gagal menulis → prompt **Save As**.

---

## 13. Export

Deliverable on-demand (mis. untuk sign-off). Kolom Status di export diambil dari
**verdict** (Pass/Failed/Skip) + catatan tester. **Saat export, munculkan dialog yang
menanyakan apakah kredensial di-redact atau tidak** — bukan otomatis. Bila redact dipilih,
semua nilai bertanda `sensitive: true` disamarkan. Export PDF/Word menyusul.

---

## 14. Alur New / Open

- **New project** → langsung ke tab **Build** (fokus menyusun definisi).
- **Open** (project yang sudah ada) → langsung ke tab **Run** (fokus menjalankan & menilai).

---

## 15. Stack teknis & keputusan arsitektur

- **Wails** (Go + webview). Eksekusi di sisi Go; UI diberi update realtime lewat Wails
  events (stream log, perubahan `vars`).
- **YAML: `github.com/goccy/go-yaml`**. **AST adalah source of truth**; Form/Code/Preview
  adalah proyeksi. Round-trip penjaga-komentar hanya andal lewat manipulasi AST (bukan
  Marshal/Unmarshal struct). Konsekuensi:
  - **Wajib block style** — komentar tak bisa diekstrak andal dari flow style; ada lint
    yang menolak `[..]`/`{..}`.
  - Reattach komentar saat menambah/menghapus node bersifat **best-effort**; editan pada
    node yang sudah ada terjaga mulus.
  - Bungkus interaksi YAML di package **`yamlstore`** agar mudah ganti implementasi (fork
    `nobl9/go-yaml` sebagai cadangan).
- **Scripting: goja** (JS embedded, sandboxed, timeout interrupt).
- **Environment & verdict = state aplikasi**, bukan bagian definisi yaml.
- **Frontend**: Wails webview + **Tailwind CSS** (utilities-first; ekstrak komponen dengan
  `@apply` di `@layer components`; token warna/font di `tailwind.config`, dipetakan ke CSS
  variables untuk switch tema). Tema terang, aksen biru, font IBM Plex (Sans/Mono).

---

## 16. Roadmap (ditunda)

Tidak mengubah arsitektur inti:

- **Mode `manual`** — langkah yang diverifikasi manusia tanpa eksekusi (tester langsung
  kasih verdict). Field `steps`/`expected` sudah menyiapkan jalannya.
- **Script preamble** — kumpulan fungsi JS bersama (level chain/yaml) untuk dipanggil
  semua pre/post script.
- **Authoring chain params & environment di Build** — form pengaturannya (saat ini chain
  param terisi di Run; environment dikelola lewat top bar).
- **Export PDF/Word**.
- **Dark theme + tombol switch**.
- **Snippet project-local** — bisa di-share lewat repo.
