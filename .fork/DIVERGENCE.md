# DIVERGENCE — daftar penyimpangan dari upstream

Daftar file upstream yang **sengaja** kita ubah, beserta alasannya.

Kenapa dicatat: `upstream-diff.sh` bisa memberitahu file mana yang bertabrakan, tapi
tidak bisa memberitahu *kenapa* kita mengubahnya. Saat backport nanti menabrak salah
satu file di sini, catatan ini yang menentukan apakah perubahan upstream bisa diterima
apa adanya, perlu digabung, atau harus ditolak.

## Prinsip

Urutan preferensi saat menambah kemampuan — dari paling murah ke paling mahal:

1. **Path baru di `.fork/`** — upstream tidak pernah memakainya, jadi konflik hampir
   nol. Tapi **verifikasi dulu dengan `git check-ignore -v`**: pola glob upstream bisa
   menjangkau ke dalam direktori baru. Terbukti nyata — pola `**/bin` (`.gitignore:34`)
   menelan `.fork/bin/`, itu sebabnya foldernya dinamai `tools/`.
2. **Module baru di `plugins/<nama>/`** — pola resmi upstream. Tiap plugin punya `go.mod`
   sendiri. Konflik hanya di titik registrasi, bukan di logic.
3. **Token/variabel yang sudah ada** — mis. `ui/app/globals.css` punya 138 CSS custom
   property. Rebranding total bisa lewat perubahan nilai, tanpa menyentuh 636 file komponen.
4. **Ubah file upstream** — pilihan terakhir. Wajib dicatat di sini.

Yang **tidak** kita lakukan:

- **Rename module path Go.** 824 dari 1.126 file Go mereferensikan `maximhq/bifrost`.
  Rename murni kosmetik (import path tidak terlihat user) tapi membuat setiap backport
  konflik di semua file itu. Branding dilakukan di UI dan metadata.
- **Mengedit `.gitignore`.** Itu file upstream. Artefak lokal masuk
  `.git/info/exclude` lewat `.fork/tools/bootstrap.sh`.
- **Restrukturisasi folder upstream.** Memindah file menjamin konflik di setiap backport,
  dengan imbalan yang murni kosmetik.

## Cek divergensi saat ini

```bash
git diff --name-only fork-base..main -- . ':(exclude).fork'
```

---

## Daftar penyimpangan

### Belum ada

Per 2026-08-06, sub-proyek A hanya **menambah** `.fork/` dan tidak mengubah satu pun
file upstream. Divergensi masih nol.

Penambahan (bukan penyimpangan):

| Path | Isi |
|---|---|
| `.fork/specs/` | design doc per sub-proyek |
| `.fork/tools/bootstrap.sh` | setup ulang `.git/info/exclude` (idempoten) |
| `.fork/tools/upstream-diff.sh` | analisis tabrakan backport |
| `.fork/BACKPORT.md` | log adopsi upstream |
| `.fork/DIVERGENCE.md` | file ini |

## Divergensi yang sudah diketahui akan datang

Dicatat lebih awal supaya tidak mengejutkan saat backport pertama:

**Penyamaran identitas upstream (sub-proyek D).** Response publik membocorkan identitas
provider hulu di 6 titik — terverifikasi empiris dari server lokal:

| Titik | Isi bocor |
|---|---|
| `chat/completions` → `model` | `amanai/kimi-k3` |
| chunk streaming → `model` | campur `amanai/kimi-k3` & `kimi-k3` |
| `/v1/models` → `alias` | `amanai/kimi-k3` |
| `/v1/models` → `owned_by` | `amanai` |
| `extra_fields.routing_info.resolved_key_alias` | `model_id: amanai/kimi-k3` |
| `extra_fields.provider_response_headers` | `X-Amanai-Served-By`, `X-Amanai-Direct` (URL hulu), `X-Amanai-Request-Id` |

Rencana: plugin `HTTPTransportPlugin` di `plugins/`, sehingga core **nol disentuh** dan
divergensi tetap nol. Ini alasan pendekatan plugin dipilih ketimbang patch core.

Dua batasan yang wajib dijaga saat mengerjakannya:

- **Jangan strip di sisi log.** Tabel `logs` menyimpan `model`, `alias`,
  `canonical_model_name`, `alias_model_family` terpisah — diperlukan untuk audit dan
  pelacakan biaya. Penyamaran hanya boleh terjadi di batas response publik.
- **Jangan hapus `Model.Alias` dari struct.** Field itu dibaca di
  `transports/bifrost-http/handlers/inference.go:895` dan
  `transports/bifrost-http/integrations/router.go:1802` sebagai fallback lookup harga.

Catatan: `ExtractProviderResponseHeaders` (`core/providers/utils/utils.go:597`) memakai
**blocklist**, bukan allowlist — hanya menyaring header transport, sisanya diteruskan
apa adanya. Itu sebabnya header `X-Amanai-*` lolos.
