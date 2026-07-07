# `docs/skill/` — Toolkit untuk project user

Isi folder ini **bukan** kode aplikasi UATron. Ini artefak yang di-**copy ke
project user** supaya AI assistant bisa membantu menulis `uat.yml` dan supaya
CI / pre-commit bisa memvalidasinya tanpa membuka aplikasi.

| File | Salin ke | Fungsi |
| --- | --- | --- |
| [`SKILL.md`](SKILL.md) | `<project>/SKILL.md` (root) | Instruksi untuk AI assistant tentang skema, aturan, dan contoh `uat.yml`. |
| [`validate-uat.js`](validate-uat.js) | `<project>/scripts/validate-uat.js` | Validator standalone Node.js untuk `uat.yml`. |

Setelah disalin, path yang muncul di dokumen ini (mis. `scripts/validate-uat.js`)
adalah path **relatif ke project user**, bukan ke repo UATron.

---

## `validate-uat.js`

Validator standalone untuk `uat.yml`. Berguna di **pre-commit hook**, **CI**,
atau saat menulis skenario baru sebelum membuka aplikasi.

### Instalasi

```powershell
# Sekali saja
npm install --save-dev js-yaml
```

Atau, kalau proyek Anda belum punya `package.json`:

```powershell
npm init -y
npm install --save-dev js-yaml
```

### Penggunaan

```powershell
# Dasar
node scripts/validate-uat.js path\to\uat.yml

# Sembunyikan warning
node scripts/validate-uat.js path\to\uat.yml --no-warnings

# Warning dihitung sebagai error (exit 1)
node scripts/validate-uat.js path\to\uat.yml --strict

# Output JSON (buat CI)
node scripts/validate-uat.js path\to\uat.yml --json

# Bantuan
node scripts/validate-uat.js --help
```

### Yang divalidasi

- **Struktur wajib** — `version`, `name`, `chains` (minimal 1).
- **Block-style only** — menolak flow `[..]` / `{..}` inline (menghormati
  komentar, string, dan block scalar).
- **Deklarasi input** — `type` valid (`text|password|select|boolean|number`);
  `type: select` wajib punya `options`.
- **Tiap test** — `id` unik, `name` ada, `mode` valid, dan blok mode
  (`http`/`command`) sesuai.
- **Referensi `${...}`** — `${global.x}` / `${params.x}` / `${os.x}` /
  `${env.name}` menunjuk ke sesuatu yang dideklarasikan; tidak boleh ada
  operator/fungsi (lookup saja); `${vars.x}` tidak boleh di konteks
  early-resolve (`config.http`).
- **Warning** — kredensial di `default:`, penggunaan `process.env` di script,
  dot-navigation di placeholder, dsb.

### Exit code

| Code | Arti |
| --- | --- |
| `0` | Valid (mungkin ada warning). |
| `1` | Ada error — atau ada warning saat `--strict`. |
| `2` | Argumen salah, file tidak ditemukan, atau `js-yaml` belum terpasang. |

### Contoh integrasi CI

**GitHub Actions:**

```yaml
- run: npm install --save-dev js-yaml
- run: node scripts/validate-uat.js uat.yml --strict
```

**Pre-commit (Husky):**

```json
// .husky/pre-commit
node scripts/validate-uat.js uat.yml || exit 1
```

**PowerShell wrapper (opsional):**

```powershell
# scripts/validate-uat.ps1
node "$PSScriptRoot\validate-uat.js" @args
```
