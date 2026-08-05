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

Lalu jalankan dan pastikan data existing tetap utuh (lihat angka baseline di spec
sub-proyek A).

---

## Log

Format: tanggal | rentang/commit upstream | keputusan | alasan

### 2026-08-06 — fork dibuat di `transports/v1.6.3`

Base sengaja dipilih di v1.6.3, bukan versi terbaru, karena schema-nya persis match
data existing. Terverifikasi: tidak ada schema migration yang jalan saat start
(migration count tetap 69), dan data utuh (1 provider, 1 key, 23 log).

Belum ada backport.

**Diketahui tertinggal:** upstream sudah di `transports/v1.6.8`, dan ada
`v2.0.0-prerelease1/2`. Kenaikan ke v1.6.8 direncanakan sebagai latihan backport
pertama memakai workflow ini.

Hasil analisis awal (`upstream-diff.sh transports/v1.6.3 transports/v1.6.8 core/`):
211 file berubah di `core/`, **nol tabrakan** — wajar, karena belum ada divergensi.
