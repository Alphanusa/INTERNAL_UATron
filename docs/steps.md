# UATron — Langkah Pengembangan

Dibagi jadi step kecil yang **tiap step-nya bisa dijalankan & dicek** sebelum lanjut.
Urutannya sengaja: fondasi dulu, lalu mesin eksekusi, lalu Run UI (nilai inti muncul
cepat), baru environment/penyimpanan, dan terakhir Build UI (Form↔Code sync — bagian
tersulit) plus ekstra.

Aturan main: jangan lanjut ke step berikutnya sebelum semua kotak **Cek** di step
sekarang kelar.

---

## Fase A — Fondasi

### Step 0 · Scaffold Wails
Goal: kerangka app jalan, jembatan Go↔frontend hidup.
- [ ] `wails dev` membuka window kosong tanpa error.
- [ ] Satu method Go bisa dipanggil dari JS dan mengembalikan nilai (mis. `Ping()`).
- [ ] Build produksi (`wails build`) menghasilkan binary yang bisa dibuka.

### Step 1 · Baca & parse `uat.yml` (`yamlstore`)
Goal: load yaml → model, lewat AST goccy, dibungkus package `yamlstore`.
- [ ] Load `uat.yml` contoh → model berisi `config`, `global`, semua `chains` & `tests`.
- [ ] YAML rusak → pesan error yang jelas (baris/alasan), bukan crash.
- [ ] Lint menolak flow style (`[..]`/`{..}`) dengan pesan yang bisa dibaca.
- [ ] AST tersimpan sebagai source of truth (bukan cuma struct hasil unmarshal).

### Step 2 · Preview dokumen (read-only)
Goal: frontend merender model jadi dokumen (chains → tests → field manusia). Belum bisa edit.
- [ ] Buka contoh yml → tampil semua chain, test, `description`, `steps`, `expected`.
- [ ] `params` per test tampil sebagai penanda.
- [ ] Ganti file yml → preview ikut berubah.

---

## Fase B — Mesin eksekusi

### Step 3 · Engine templating `${...}`
Goal: resolver lookup untuk `global`/`params`/`vars`/`os`/`env.name`.
- [ ] `${vars.x}` di string biasa → tersubstitusi jadi string.
- [ ] Satu token utuh bertipe `number`/`boolean` → hasil bertipe (bukan string).
- [ ] `$${` keluar sebagai literal `${`.
- [ ] `config.http`/`base_url` hanya menerima `${global}`/`${os}`/`${env.name}` (lint).
- [ ] Unit test menutup semua kasus di atas.

### Step 4 · Executor `command`
Goal: jalankan command (exec/args/cwd/env/stdin), tangkap hasil.
- [ ] Command sederhana → `exit_code`, `stdout`, `stderr`, `duration_ms` benar.
- [ ] `args`/`env` yang mengandung `${...}` terinterpolasi sebelum jalan.
- [ ] Command tak ditemukan / error → ditandai error eksekusi yang jelas (tidak crash).

### Step 5 · Executor `http`
Goal: kirim request (method/url/headers/body) + timeout, tangkap response.
- [ ] Hit endpoint → `status`, `headers`, `body`, `json`, `duration_ms` tertangkap.
- [ ] `url`/`headers`/`body` dengan `${...}` terinterpolasi.
- [ ] `timeout` dari `config.http` dihormati.
- [ ] Body JSON menerima nilai bertipe (angka tetap angka, dari Step 3).

### Step 6 · Scripting goja
Goal: pre/post script dengan konteks benar, sandbox, timeout.
- [ ] `post_script` http bisa `vars.token = response.json.token` → tersimpan.
- [ ] `post_script` command bisa baca `result.stdout`/`exit_code`.
- [ ] `pre_script` bisa tulis `vars`, baca `params`/`global`/`os`.
- [ ] `console.log` tertangkap (nanti dialirkan ke Log).
- [ ] `while(true)` diinterupsi timeout, app tidak nge-hang.
- [ ] Script tidak bisa akses fs/network.

### Step 7 · Siklus eksekusi & aliran `vars`
Goal: rangkai 7 langkah per test; sekuensial; `vars` mengalir; chain terisolasi.
- [ ] Chain: TC-001 set `vars.token` → TC-002 pakai `${vars.token}` berhasil.
- [ ] Chain kedua tidak melihat `vars` chain pertama.
- [ ] Urutan langkah benar: pre → interpolasi → eksekusi → capture → post.
- [ ] Run per-test, per-chain (reset vars chain), run-all, run-from-here jalan.

---

## Fase C — Run UI (nilai inti)

> Sampai sini pakai environment implisit `default` (nilai = default dari yaml).

### Step 8 · Layar Run: hasil, log, verdict
Goal: jalankan test dari UI, lihat hasil live, nilai manual.
- [ ] Klik Run → Hasil aktual terisi (response body / stdout, expandable).
- [ ] Panel Log men-stream realtime (request/response, stdout, `console.log`) via Wails events.
- [ ] Inspector variabel update live saat `vars` berubah; `sensitive` di-mask + reveal.
- [ ] Verdict Pass/Failed/Skip + catatan per test; kosong = belum dinilai.
- [ ] Progress bar ber-segmen (hijau/merah/abu/kosong) update saat verdict diubah.
- [ ] Parameter chain (form bertipe) bisa diisi sebelum run chain.

---

## Fase D — Environment & penyimpanan

### Step 9 · Environment (sisi app) + cache per-env
Goal: profil environment beserta cache terpisah tiap environment.
- [ ] Baseline `default` otomatis ada (mantulkan default yaml).
- [ ] Tambah environment → form berisi semua `global`, terisi default, bisa diubah.
- [ ] Ganti environment aktif → `${global.base_url}` ikut berubah saat run.
- [ ] Nilai `sensitive` diisi di UI, tidak masuk yaml.
- [ ] Rename environment (termasuk `default`) → state tetap nyambung; nama dobel ditolak; hapus semua → `default` dibuat ulang.
- [ ] Cache tiap env: file tersembunyi, otomatis masuk `.gitignore`.

### Step 10 · Penyimpanan & autosave
Goal: autosave ala Word + resume + New/Open.
- [ ] Edit definisi → autosave ke `.yml`; hasil/verdict → autosave ke cache env.
- [ ] Tutup lalu buka app → dokumen lanjut di kondisi terakhir (per environment).
- [ ] Folder read-only → muncul prompt Save As, tidak kehilangan data.
- [ ] New project → buka tab Build; Open → buka tab Run.
- [ ] Indikator dirty muncul saat ada perubahan belum tersimpan.

---

## Fase E — Build UI (editor)

### Step 11 · Sub-editor Code (YAML mentah)
Goal: edit YAML teks, syntax highlight, reparse → preview live.
- [ ] Ketik di editor → preview update.
- [ ] Highlight: key/string/number/`${...}`/komentar terbedakan.
- [ ] YAML sementara invalid → error tampil, model valid terakhir dipertahankan (UI tidak rusak).

### Step 12 · Sub-editor Form + sync 2-arah
Goal: form visual mode-aware, sinkron dua arah dengan Code lewat AST (komentar terjaga).
- [ ] Form `http` (Method/URL/Headers) beda dari `command` (Executable/Args/Env).
- [ ] Tambah/hapus parameter/header/argument; parameter punya pilihan tipe.
- [ ] Edit di Form → Code update **tanpa menghapus komentar** yang sudah ada.
- [ ] Edit di Code → Form ikut menyesuaikan.
- [ ] Ganti test lewat selector → Form & preview sinkron.

---

## Fase F — Ekstra & poles

### Step 13 · Snippet
Goal: library snippet (scaffold), insert & save-as-snippet.
- [ ] "Save as snippet" dari test → muncul di palette (tersimpan di userdata).
- [ ] Insert snippet → test utuh muncul di chain aktif, bebas diedit.
- [ ] Ubah snippet → test yang sudah terlanjur dibuat **tidak** ikut berubah.

### Step 14 · Export
Goal: export deliverable dengan dialog redact; status dari verdict.
- [ ] Export → muncul dialog "redact kredensial?" (bukan otomatis).
- [ ] Redact aktif → semua nilai `sensitive` disamarkan di output.
- [ ] Kolom status di output = verdict Pass/Failed/Skip + catatan tester.

### Step 15 · Poles
Goal: resize panel, tema, error state, keyboard.
- [ ] Panel bisa di-resize; ukuran tersimpan antar sesi.
- [ ] Tema terang default; struktur token siap untuk switch tema.
- [ ] Global baru ditambah di yaml → app menandai environment yang perlu isi nilainya.
- [ ] Error eksekusi (request gagal, command tak ada, script throw) tampil jelas tapi verdict tetap manusia.

---

## Titik "MVP bisa dipakai"

Setelah **Step 8** (dengan yml ditulis tangan), UATron sudah bisa: jalanin skenario
command+http, lihat hasil & log, dan beri verdict. Itu MVP paling awal yang layak dicoba
di kerjaan nyata. Step 9–15 menambah kenyamanan (environment, autosave, editor visual,
export), bukan mengubah inti.
