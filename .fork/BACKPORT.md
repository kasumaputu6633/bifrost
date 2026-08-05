# BACKPORT — log adopsi perubahan upstream

Catatan tiap perubahan upstream yang **diadopsi** atau **ditolak**, beserta alasannya.

Tujuannya bukan formalitas: tanpa log ini, enam bulan dari sekarang kita tidak akan
ingat kenapa suatu fix dilewati, dan berisiko mengadopsi ulang sesuatu yang sudah
sengaja ditolak.

## Konteks fork

- Fork base: tag `transports/v1.6.3` (commit `df1644338`)
- Penanda tetap: branch `fork-base` — **jangan pernah dipindah**
- Branch kerja: `main`
- Remote `upstream` = `maximhq/bifrost` (fetch saja; push URL sudah dinetralkan)

## Cara analisis

```bash
git fetch upstream --tags
.fork/tools/upstream-diff.sh transports/v1.6.3 transports/v1.6.8          # semua path
.fork/tools/upstream-diff.sh transports/v1.6.3 transports/v1.6.8 core/    # per module
```

Script mencetak 3 daftar. Yang menentukan adalah **daftar 2 (TABRAKAN)** — file yang
upstream ubah *dan* sudah kita simpangkan. Hanya itu yang butuh review manual; sisanya
relatif aman.

Tag upstream dibuat **per-module** (208 `transports`, 175 `core`, 165 `framework`, dst),
jadi fix di `core` bisa diambil tanpa menarik `transports`.

Ingat: semua tag upstream adalah **annotated tag**. Bandingkan SHA selalu dengan
`^{commit}`, kalau tidak yang dibandingkan adalah SHA objek tag.

## Setelah adopsi

Verifikasi wajib sebelum menandai selesai:

```bash
export NVM_DIR="$HOME/.nvm" && . /opt/homebrew/opt/nvm/nvm.sh && nvm use
export USE_INFISICAL=0 npm_config_cache="$PWD/.npm-cache"
make build LOCAL=1
```

Lalu jalankan server dan cek dua hal:

**1. Data existing utuh** — baseline per 2026-08-06:

| Ukuran | Nilai |
|---|---|
| `config_providers` | 1 (`heyputu`) |
| `config_keys` | 1 |
| `logs` | 29 |
| `migrations` | 69 |

Migration count naik = upstream menjalankan schema migration. Itu **satu arah**;
pastikan backup ada sebelum menerimanya.

**2. Isolasi log store** — kirim satu request, lalu bandingkan:

```bash
sqlite3 data/logs.db 'SELECT COUNT(*) FROM logs;'                  # harus naik
sqlite3 ~/.config/bifrost/logs.db 'SELECT COUNT(*) FROM logs;'     # harus tetap
```

Angka log yang stabil saja tidak cukup sebagai bukti: itu bisa berarti data aman, atau
file-nya tidak pernah ditulis sama sekali. Cek ini memaksa pembuktian **arah tulisan**.

Alasannya konkret — pernah terjadi: baris di `config_log_store` menyimpan path absolut
ke `~/.config/bifrost/logs.db`, dan path tersimpan itu **menang atas flag `-app-dir`**.
Jadi `-app-dir` bukan jaminan isolasi. Kalau backport menyentuh
`transports/bifrost-http/lib/config.go` atau `framework/logstore/`, cek ini wajib.

---

## Log

Format: tanggal | rentang/commit upstream | keputusan | alasan

### 2026-08-06 — fork dibuat di `transports/v1.6.3`

Base sengaja dipilih di v1.6.3, bukan versi terbaru, karena schema-nya persis match
data existing. Terverifikasi: tidak ada schema migration yang jalan saat start
(migration count tetap 69), dan data utuh (1 provider, 1 key).

Belum ada backport.

**Diketahui tertinggal:** upstream sudah di `transports/v1.6.8`, dan ada
`v2.0.0-prerelease1/2`. Kenaikan ke v1.6.8 direncanakan sebagai latihan backport
pertama memakai workflow ini.

Hasil analisis awal (`upstream-diff.sh transports/v1.6.3 transports/v1.6.8 core/`):
211 file berubah di `core/`, **nol tabrakan** — wajar, karena belum ada divergensi.

### 2026-08-06 — perbaikan isolasi log store (bukan backport)

Ditemukan saat verifikasi: log request tidak masuk ke `data/logs.db`. Penyebabnya baris
di `config_log_store` menyimpan **path absolut** ke `~/.config/bifrost/logs.db`, dan
path tersimpan itu menang atas flag `-app-dir`.

Akibatnya request pengujian menulis ke instalasi lama (23 → 29 log). Tidak ada data
hilang — log asli terverifikasi **superset murni** dari salinan fork (nol baris di fork
yang tak ada di asli). `config.db` asli tidak pernah ditulis (mtime tetap, WAL 0 byte).

Penanganan:

1. `logs.db` asli (29 baris) dipindah ke `data/logs.db`
2. Baris `config_log_store` dihapus → path kembali diturunkan dari `-app-dir`
   (`transports/bifrost-http/lib/config.go:777`)
3. Terverifikasi: request baru menambah `data/logs.db` (29 → 30), sementara
   `~/.config/bifrost/logs.db` tetap 29

Baseline log jadi **29** (bukan 23 seperti tercatat sebelumnya).

Tidak ada file upstream yang diubah — perbaikan murni di sisi data. Tapi ini memunculkan
kriteria verifikasi baru (cek arah tulisan) yang kini wajib di setiap backport.
