# Sub-proyek A — Fork Hygiene & Backport Workflow

Tanggal: 2026-08-06
Status: design (menunggu review)

## Tujuan

Membangun fondasi supaya fork Bifrost ini bisa:

1. Dikustomisasi penuh (system, style, UI/UX) tanpa takut kehilangan commit.
2. Tetap mengadopsi bugfix/update upstream **secara selektif** — analisis dulu, baru ikuti.

Sub-proyek ini **tidak** mengubah kode aplikasi. Hanya struktur repo, git, dan tooling.

## Konteks

Fork base: tag `transports/v1.6.3` (dipilih karena schema-nya persis match data existing,
sudah diverifikasi: 1 provider, 1 key, 23 log, 69 migration, tidak ada migration baru saat start).

Skala codebase yang jadi pertimbangan desain:

| Area | Angka | Implikasi |
|---|---|---|
| File Go total | 1.126 | — |
| File Go yang refer `maximhq/bifrost` | 824 (73%) | rename module path = 824 file konflik permanen |
| File UI (`.tsx`/`.ts`/`.css`) | 636 | — |
| LOC UI | 106.794 | restyling pasti menyentuh file upstream |
| shadcn primitives | 67 | — |
| `ui/app/globals.css` | 424 baris, 138 CSS custom property | rebranding bisa lewat 1 file |

Stack UI (terverifikasi): **Vite 8 + TanStack Router + React 19 + Tailwind 4**.
Bukan Next.js. Sisa Next.js masih ada sebagai vestigial (`"rsc": true` di
`components.json`, dependency `next-themes`, `rm -rf ui/.next` di target `build-ui`)
tapi tidak aktif.

Posisi upstream saat ini: tag `transports` terbaru **v1.6.8** (fork base 5 patch di belakang),
dan ada **v2.0.0-prerelease1/2**. Branch `dev` = 523 commit di depan fork base.
Tag upstream dibuat **per-module** (208 `transports`, 175 `core`, 165 `framework`, dst),
jadi backport bisa diambil per-module tanpa menarik yang lain.

## Keputusan desain

### 1. Hard fork secara arah, tapi module path Go tetap `maximhq/bifrost`

Kepemilikan dan arah produk sepenuhnya milik kita. Namun **module path Go tidak di-rename.**

Alasan: rename menyentuh 824 file. Perubahannya murni kosmetik (nama import tidak
terlihat user), tapi biayanya membuat setiap backport konflik di semua file tersebut —
merusak tujuan utama sub-proyek ini. Branding dilakukan di UI dan metadata, bukan di
import path.

### 2. Model branch

```
upstream (remote, read-only)  →  github.com/maximhq/bifrost
  ├─ tag transports/v1.6.3       ← fork base, dipin
  └─ branch upstream/dev         ← untuk analisis saja, tidak pernah di-merge buta

lokal:
  main         ← branch kerja utama (dibuat dari tag transports/v1.6.3)
  fork-base    ← branch penanda, TIDAK PERNAH bergerak
```

`fork-base` adalah komponen kunci. Fungsinya menjawab satu pertanyaan yang jadi dasar
seluruh proses backport: *"file apa saja yang sudah aku simpangkan dari aslinya?"*

```
git diff --name-only fork-base..main
```

Tanpa penanda tetap ini, setelah puluhan commit kita kehilangan kemampuan membedakan
kode sendiri dari kode upstream — dan backport selektif berubah jadi menebak.

Remote `origin` di-rename menjadi `upstream` untuk menegaskan sifatnya read-only dan
mencegah push ke repo orang lain.

### 3. Direktori `.fork/`

Semua artefak khusus fork ditaruh di path yang upstream tidak pernah pakai, sehingga
bebas konflik:

```
.fork/
├── specs/                 # design doc per sub-proyek (termasuk file ini)
├── BACKPORT.md            # log tiap fix upstream: diadopsi / ditolak + alasan
├── DIVERGENCE.md          # daftar file yang sengaja disimpangkan + alasan
└── tools/
    ├── bootstrap.sh       # setup ulang hal yang tidak ikut ter-clone (idempoten)
    └── upstream-diff.sh   # tooling analisis backport
```

**Nama `tools/`, bukan `bin/`.** `.gitignore` upstream baris 34 punya pola `**/bin`,
yang akan menelan `.fork/bin/` sehingga script-nya tidak bisa di-commit. Ini contoh
konkret bahwa "path baru = bebas konflik" tidak otomatis benar: pola glob upstream bisa
menjangkau subfolder di dalam direktori baru. Path baru perlu diverifikasi dengan
`git check-ignore -v`, bukan diasumsikan.

Alasan serupa membuat `.fork/tmp/` tidak perlu didaftarkan manual — pola `tmp/`
(baris 30) sudah mencakupnya.

Ini menerapkan prinsip overlay untuk bagian yang memang bisa diisolasi. Untuk bagian
yang tidak bisa (restyling UI), divergensi diterima secara sadar dan dicatat di
`DIVERGENCE.md`.

### 4. Prosedur backport

Empat langkah, dijalankan saat mau mengadopsi sesuatu dari upstream:

1. **Ambil data**: `git fetch upstream --tags`
2. **Lihat perubahan** pada module yang diminati:
   `git log --oneline transports/v1.6.3..transports/v1.6.8 -- core/`
3. **Deteksi tabrakan**: silangkan file yang diubah upstream dengan file yang kita ubah
   (`fork-base..main`). Hasil irisan = butuh review manual. Sisanya aman di-cherry-pick.
4. **Adopsi → verifikasi → catat** keputusan di `.fork/BACKPORT.md`.

Langkah 3 adalah inti dari "selektif". `upstream-diff.sh` mengotomasi langkah 2–3 dan
mencetak tiga daftar: file yang aman, file yang bertabrakan, dan file yang kita ubah
tapi tidak disentuh upstream.

### 5. Kebersihan repo

| Item | Kondisi | Tindakan |
|---|---|---|
| detached HEAD di tag | commit berisiko hilang | buat branch `main` + `fork-base` |
| `.npm-cache/` | belum di-ignore | tambah ke `.git/info/exclude` |
| `data/` | isi `.db` sudah ke-ignore (`.gitignore:46`) | tambah `data/` ke `.git/info/exclude` |
| `go.work`, `go.work.sum` | sudah di-ignore upstream (baris 39–40) | biarkan |
| 3× `tests/cmd/*/go.mod` | auto-edit `make setup-workspace` (`core v1.6.2`→`v1.6.3`) | **revert**, bukan perubahan kita; akan regenerate sendiri |

**`.gitignore` upstream tidak disentuh.** Menambah baris di situ akan menciptakan
permukaan konflik baru — dan konflik paling sering terjadi tepat di akhir file, tempat
kedua pihak sama-sama menambahkan baris. Itu bertentangan dengan prinsip desain di
bagian 3.

`.npm-cache/` dan `data/` adalah artefak **lokal & spesifik mesin** (bukan sesuatu yang
layak diversikan), jadi `.git/info/exclude` adalah tempat yang secara semantik benar.
File tersebut sudah dipakai di repo ini (berisi entri dari tooling Kilo Code), jadi kita
hanya menambah, tidak menimpa.

Konsekuensi: `.git/info/exclude` tidak ikut ter-clone. Karena itu penambahan entri
dilakukan lewat `.fork/tools/bootstrap.sh` yang idempoten, sehingga bisa dijalankan ulang
setelah clone baru.

`data/config.db` berisi API key provider. Sudah tercakup `*.db` dari upstream, dan entri
`data/` memberi lapisan kedua.

## Verifikasi

Sub-proyek ini dianggap selesai bila **semua** terpenuhi:

1. `git symbolic-ref -q HEAD` → `refs/heads/main` (tidak detached lagi)
2. `git status --porcelain` → bersih
3. `git rev-parse fork-base` == `git rev-parse transports/v1.6.3^{commit}` (= `df16443`)

   `transports/v1.6.3` adalah **annotated tag**, jadi `git rev-parse` tanpa `^{commit}`
   mengembalikan SHA objek tag (`de46d5e`), bukan SHA commit (`df16443`). Suffix
   `^{commit}` wajib, kalau tidak perbandingan gagal padahal setup-nya benar.
   Hal yang sama berlaku untuk semua tag upstream.
4. `git remote` → hanya `upstream`
5. `.fork/tools/upstream-diff.sh` jalan dan menghasilkan 3 daftar tanpa error
6. `make build LOCAL=1` tetap sukses (env: `USE_INFISICAL=0`, `npm_config_cache`, Node 22.12.0)
7. Data existing tetap utuh: 1 provider, 1 key, 69 migration, 29 log
8. **Isolasi log store terbukti.** Kirim satu request, lalu bandingkan:
   `data/logs.db` harus bertambah, `~/.config/bifrost/logs.db` harus **tetap**.

   Kriteria #7 sendirian memberi rasa aman palsu. Angka log yang stabil bisa berarti
   dua hal yang berlawanan: datanya aman, atau file itu tidak pernah ditulis sama
   sekali. Cek yang tidak bisa gagal bukan cek. Kriteria #8 memaksa pembuktian arah
   tulisan, bukan hanya kelestarian angka.

## Batasan

- Semua operasi **lokal**. Tidak ada `push`, tidak membuat repo remote. Kalau nanti fork
  mau disimpan ke GitHub sendiri, itu keputusan terpisah dan ditanyakan lebih dulu.
- Tidak menyentuh kode aplikasi (Go maupun UI).
- Tidak menaikkan versi ke v1.6.8. Kenaikan itu direncanakan sebagai **latihan backport
  pertama** memakai workflow ini, setelah sub-proyek A selesai.

### Koreksi: `~/.config/bifrost` sempat tertulis

Rencana awal menyatakan `~/.config/bifrost` tidak akan disentuh. **Itu tidak terpenuhi.**

Penyebabnya: baris di tabel `config_log_store` menyimpan **path absolut** ke
`~/.config/bifrost/logs.db`. Path tersimpan itu menang atas flag `-app-dir`, jadi
meskipun server dijalankan dengan app-dir `data/`, plugin logging tetap menulis ke file
lama. Request pengujian menambah 6 baris log di sana (23 → 29).

Tidak ada data yang hilang — terverifikasi log asli adalah **superset murni** dari salinan
fork (nol baris di fork yang tak ada di asli). Penanganannya:

1. `logs.db` asli (29 baris, superset) dipindah ke `data/logs.db`
2. Baris `config_log_store` dihapus, sehingga path kembali diturunkan dari `-app-dir`
   (lihat `transports/bifrost-http/lib/config.go:777`)
3. Terverifikasi: request baru menambah `data/logs.db` (29 → 30) sementara
   `~/.config/bifrost/logs.db` tetap 29

Pelajaran yang mengubah desain: **flag `-app-dir` bukan jaminan isolasi** kalau ada path
absolut tersimpan di dalam config store. Karena itu kriteria verifikasi #8 ditambahkan —
mengukur arah tulisan, bukan hanya kelestarian angka.

`config.db` asli tidak pernah ditulis (mtime tetap, WAL 0 byte).

## Catatan environment

Diperlukan tiap kali build (hasil temuan saat setup):

```bash
export NVM_DIR="$HOME/.nvm" && . /opt/homebrew/opt/nvm/nvm.sh && nvm use   # Node 22.12.0
export USE_INFISICAL=0                       # Makefile default maksa Infisical CLI → exit 1
export npm_config_cache="$PWD/.npm-cache"    # ~/.npm punya 277 file root-owned
make build LOCAL=1                           # LOCAL=1 wajib: pakai go.work, agar edit lokal terpakai
```

Toolchain: Go 1.26.5, Node 22.12.0 (`.nvmrc`), nvm 0.40.6.

Backup data: `~/Programming/bifrost-data-backup-20260806-000818/` (integrity_check ok).

## Sub-proyek lanjutan (di luar scope A)

- **B. Design system & theming** — token brand lewat `globals.css`, konflik minim
- **C. UI/UX per area** — workspace, logs, provider config; bertahap per halaman
- **D. Fitur baru gateway** — via plugin Go di `plugins/`, core tidak disentuh
