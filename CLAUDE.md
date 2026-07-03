# UATron — Panduan untuk Claude Code

UATron adalah **aplikasi desktop (Wails)** untuk **UAT orchestration**: menjalankan
skenario acceptance test yang mencampur perintah shell (`command`) dan panggilan HTTP
(`http`) dalam satu alur, lalu **tester menilai sendiri** hasilnya (Pass / Failed / Skip).
Bukan API tester biasa — pembedanya: command + http dalam satu skenario, GUI desktop,
dan verdict manusia.

## Dokumen sumber (baca dulu, urut)

1. **`docs/plan.md`** — spesifikasi fitur lengkap (16 bagian). **Sumber kebenaran** untuk fitur
   & perilaku. Kalau ragu, ikuti plan.md.
2. **`docs/steps.md`** — urutan pengembangan bertahap + checklist verifikasi ("Cek") per step.
   **Kerjakan berurutan**; jangan lanjut sebelum semua "Cek" step berjalan.
3. **`docs/uat.yml`** — contoh definisi (reference schema + testdata untuk uji manual).
4. **`docs/uatron.html`** — prototipe UI (statis, buka di browser). **Acuan visual**, bukan kode
   produksi — implementasi asli dibangun di frontend Wails, tapi tiru layout, alur, dan
   gaya (tema terang, aksen biru, font IBM Plex Sans/Mono).

## Cara mulai

1. Baca `plan.md` dan `steps.md` sepenuhnya.
2. Scaffold proyek (Step 0), lalu kerjakan step demi step sesuai `steps.md`.
3. Berhenti di akhir tiap step agar "Cek"-nya bisa diverifikasi sebelum lanjut.
4. **MVP layak dicoba setelah Step 8** (jalanin skenario + verdict, pakai yml tulis tangan).

Prompt awal yang disarankan:

> "Baca CLAUDE.md, plan.md, steps.md. Scaffold proyek Wails (Step 0), lalu lanjut sesuai
> steps.md. Berhenti di akhir tiap step supaya aku bisa memverifikasi bagian 'Cek'."

## Stack

- **Wails** — Go backend + webview frontend. `github.com/wailsapp/wails` (pakai rilis stabil
  terbaru; verifikasi versi saat `go get`). Eksekusi & IO di sisi Go; UI diberi update
  realtime lewat **Wails events** (stream log, perubahan `vars`).
- **YAML: `github.com/goccy/go-yaml`** — **AST sebagai source of truth** (round-trip
  penjaga komentar). Bungkus semua interaksi YAML di package **`yamlstore`** agar mudah
  diganti (fork `nobl9/go-yaml` sebagai cadangan).
- **Scripting: `github.com/dop251/goja`** — JavaScript embedded, sandbox, timeout interrupt.
- **Frontend** — Wails webview + **Tailwind CSS** (lihat bagian "Styling" di bawah). Tema
  terang, aksen biru, font IBM Plex Sans/Mono.

## Struktur proyek yang disarankan

```
uatron/
  main.go
  app.go                  # binding Wails (method yang dipanggil frontend)
  internal/
    model/                # tipe domain: Config, Global, Chain, Test, Param, ...
    yamlstore/            # load/save via AST goccy; round-trip komentar; lint block-style
    templating/           # resolver ${...} (typed interpolation)
    script/               # runner goja pre/post (sandbox + timeout, console.log)
    exec/                 # executor http + command
    engine/               # siklus per-test, orkestrasi run, aliran vars, isolasi chain
    environment/          # environment sisi-app + cache per-env (id stabil)
    store/                # persistensi: .yml + cache; autosave; gitignore; Save As
    export/               # export + dialog redact
  frontend/
    index.html
    src/                  # Build UI (Code/Form/Preview) + Run UI (hasil/verdict/log/vars)
  testdata/
    uat.yml               # contoh (dari repo ini)
```

## Styling (Tailwind)

Frontend di-style dengan **Tailwind CSS** — ikuti best practice-nya:

- **Utilities-first**: susun tampilan langsung dengan utility class di markup.
- **Ekstrak komponen dengan `@apply`**: kalau sebuah pola berulang atau memang perlu jadi
  komponen (mis. `.btn-primary`, `.pill`, `.vbtn`, `.mode-chip`, `.card`), bikin component
  class di `@layer components` menggunakan `@apply` — **bukan** CSS custom mentah.
- **Design token di `tailwind.config`**: warna (aksen biru, permukaan putih), font (IBM
  Plex Sans/Mono), radius, spacing didefinisikan di `theme`. Petakan lewat **CSS variables**
  supaya **switch tema** nanti cukup menukar satu blok variable (`darkMode` selector /
  `[data-theme="dark"]`) — konsisten dengan plan §11 & §15.
- Hindari `@apply` yang berlebihan untuk one-off; utility inline lebih dulu, `@apply` hanya
  saat ekstraksi komponen benar-benar berguna.
- Prototipe `uatron.html` sengaja memakai CSS biasa agar bisa dibuka langsung di browser;
  **terjemahkan ke Tailwind** saat membangun frontend asli (jaga layout, alur, dan warnanya).

## Batasan & jebakan penting — JANGAN dilanggar

- **Definisi wajib block style.** Tidak ada flow `[..]`/`{..}` di `uat.yml`. Comment
  preservation goccy hanya andal via AST + block style; sediakan lint yang menolak flow.
- **AST = source of truth.** Form, Code, dan Preview adalah proyeksi. Edit Form → serialize
  balik lewat AST agar komentar tak hilang. Reattach komentar saat menambah/menghapus node
  = best-effort; editan pada node yang sudah ada harus mulus.
- **Tidak ada assertion.** Run hanya mengeksekusi & menampilkan hasil mentah. Verdict
  **Pass/Failed/Skip (+ catatan)** diberikan manusia. `expected` adalah acuan penilaian.
- **Environment & verdict = state aplikasi, bukan di yaml.** Environment memasok nilai
  `global`; baseline bernama `default` (mantulkan `default` dari yaml). Semua environment
  bisa di-rename; minimal selalu ada satu.
- **Eksekusi sekuensial** dalam chain; `vars` mengalir antar-test; **chain terisolasi**
  (tak ada handoff runtime antar chain lewat global).
- **goja ke-sandbox** (tanpa fs/network) dan **wajib timeout interrupt**.
- **Templating `${...}` = lookup saja** (logika di script). Typed interpolation: token utuh
  ikut tipe deklarasi (number→angka, boolean→boolean). Namespace: `global` / `params` /
  `vars` / `os`, plus built-in `${env.name}`. **`${os.X}` = environment variable OS**
  (rahasia), berbeda dari fitur Environment.
- **Cache per-environment**: file **tersembunyi**, otomatis di-append ke `.gitignore`,
  di-key by **id internal stabil** (rename tak memindah file). Menyimpan nilai `sensitive`
  plaintext (justru karena itu gitignored) untuk resume.
- **Redact hanya saat export**, lewat **dialog** (ditanya) — bukan otomatis.
- **Persistensi**: `.yml` (definisi, git-tracked) + cache env (nilai/state/verdict).
  Autosave ala Word; gagal tulis → prompt **Save As**. **New project → tab Build**;
  **Open → tab Run**.

## Definition of done per step

Setiap step di `steps.md` punya daftar **Cek** konkret. Sebuah step dianggap selesai hanya
jika semua "Cek"-nya bisa didemokan/diverifikasi manual. Utamakan increment yang bisa
dijalankan, bukan kode yang belum terhubung.
