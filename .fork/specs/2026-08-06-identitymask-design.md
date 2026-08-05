# Sub-proyek D — Penyamaran Identitas Upstream (`identitymask`)

Tanggal: 2026-08-06
Status: design (menunggu review)

## Masalah

Response publik Bifrost membocorkan identitas provider hulu. Fitur alias sendiri
**sudah bekerja benar** — `id` di `/v1/models` sudah tampil `heyputu/kimi-k3`, bukan
`heyputu/amanai/kimi-k3`. Yang bocor adalah field-field lain di sekitarnya.

Enam titik kebocoran, semua terverifikasi empiris dari server lokal:

| # | Lokasi | Isi bocor | Frekuensi |
|---|---|---|---|
| 1 | `chat/completions` → `model` | `amanai/kimi-k3` | setiap request |
| 2 | chunk streaming → `model` | campur `amanai/kimi-k3` & `kimi-k3` | tiap chunk, tidak konsisten |
| 3 | `/v1/models` → `alias` | `amanai/kimi-k3` | saat listing |
| 4 | `/v1/models` → `owned_by` | `amanai` | saat listing |
| 5 | `extra_fields.routing_info.resolved_key_alias` | `model_id: amanai/kimi-k3` | setiap request |
| 6 | `extra_fields.provider_response_headers` | `X-Amanai-Served-By`, `X-Amanai-Direct: https://ai.amanai.dev`, `X-Amanai-Request-Id` | setiap request |

Nomor 1 paling berdampak (kena tiap request). Nomor 6 paling serius — bukan hanya nama
model, tapi **URL upstream** ikut terekspos.

Bukti nomor 1: klien mengirim `heyputu/kimi-k3`, response mengembalikan `amanai/kimi-k3`.

Penyebab nomor 6: `ExtractProviderResponseHeaders`
(`core/providers/utils/utils.go:597`) memakai **blocklist**, bukan allowlist — hanya
menyaring header transport (`access-control-*`), sisanya diteruskan apa adanya.

Upstream tidak menyediakan sakelar untuk ini. Yang ada hanya `send_back_raw_response`
(default off) dan `passthrough` — keduanya bukan solusi.

## Solusi

Plugin `identitymask` di `plugins/identitymask/` — module Go sendiri, mengikuti pola
resmi upstream (11 plugin sejenis sudah ada sebagai rujukan).

### Kenapa plugin, bukan patch core

Penyamaran adalah urusan **presentasi**, jadi tempatnya di batas wire — bukan di dalam
mesin yang juga memasok data ke log dan pricing.

Alternatif yang ditolak:

- **Patch core di titik converter** (`providers/utils/models.go`, `openai/chat.go`) —
  paling murah saat runtime, tapi menyentuh file upstream yang kena tiap backport.
  Bertentangan dengan strategi fork (sub-proyek A).
- **`PostLLMHook`** — dapat struct `*BifrostResponse` langsung, lebih murah. Tapi hook ini
  jalan **di dalam** pipeline core, dan post-hook urutannya LIFO. Kalau urutan plugin
  bergeser, nilai tersamar bisa ikut masuk log dan jejak biaya rusak. Terlalu rapuh untuk
  hal yang menyangkut audit.

### Batas cakupan — kenapa tepat di sini

`TransportInterceptorMiddleware` hanya dipasang ke `inferenceMiddlewares`
(`transports/bifrost-http/server/server.go:1849`), dan daftar itu hanya dipakai
`RegisterInferenceRoutes` (baris 1329). Route admin `/api/*` mendaftar lewat
`RegisterAPIRoutes` (baris 1365) dengan daftar middleware **terpisah**.

Konsekuensinya: plugin ini kena `/v1/*` tetapi **tidak** kena `/api/*`. UI admin dan log
tetap melihat identitas asli. Itu persis batas yang dibutuhkan — bukan kebetulan yang
menguntungkan, tapi properti arsitektur yang bisa diandalkan.

### Sumber nama publik

Echo balik model yang klien kirim, apa adanya. Klien mengirim `heyputu/kimi-k3` →
response `heyputu/kimi-k3`. Ini juga konvensi OpenAI, jadi bukan perilaku aneh.

Nilainya dibaca dari body request yang tersedia di hook (`req *HTTPRequest`), sehingga
tidak perlu context key baru dan tidak bergantung pada state internal core.

Untuk `/v1/models` tidak ada model di request body, jadi `owned_by` diturunkan dari
prefix provider pada `id` (`heyputu/kimi-k3` → `heyputu`).

### Aturan penyamaran

| Titik | Aksi |
|---|---|
| `model` (non-streaming) | ganti dengan model yang diminta klien |
| `model` (tiap chunk streaming) | sama |
| `alias` di `/v1/models` | buang |
| `owned_by` di `/v1/models` | ganti dengan nama provider dari prefix `id` |
| `id` di `/v1/models` | **tidak diubah** — sudah benar |
| `extra_fields` | **buang total** |

`extra_fields` dibuang seluruhnya, bukan disaring per-field. Alasannya: penyaringan
selektif berarti setiap field baru yang upstream tambahkan berpotensi bocor tanpa kita
sadari. Membuang total menutup seluruh kelas kebocoran ini sekaligus — termasuk
`raw_response` bila `send_back_raw_response` diaktifkan. Konsekuensi yang diterima:
klien kehilangan info `latency` dan `routing_info`.

### Tiga hook

| Hook | Peran | Biaya |
|---|---|---|
| `HTTPTransportPostHook` | non-streaming | body berupa `[]byte`, perlu manipulasi JSON. Pakai sonic agar tidak full re-parse |
| `HTTPTransportStreamChunkHook` | streaming | **murah** — `BifrostStreamChunk` adalah union embedded pointer dengan satu non-nil, cukup sentuh `chunk.BifrostChatResponse.Model` langsung tanpa parse JSON |
| `HTTPTransportPreHook` | no-op | wajib ada demi interface |

### Placement: `pre_builtin`

Post-hook berjalan **reverse order** (`transports/bifrost-http/handlers/middlewares.go:509`
— `for i := len(plugins) - 1; i >= 0; i--`). `InterceptChunk` juga reverse
(`transports/bifrost-http/lib/config.go:4522`). Jadi plugin di **index 0** menjalankan
post-hook **terakhir**.

`SortAndRebuildPlugins` (`lib/config.go:5024`) mengurutkan `pre_builtin`(0) → `builtin`(1)
→ `post_builtin`(2). Karena penyamaran harus jadi transformasi terakhir sebelum data ke
wire, plugin ini memakai `pre_builtin`. Kalau `post_builtin` (default), post-hook-nya
jalan lebih awal dan plugin lain masih berpeluang menulis ulang field yang sudah
disamarkan.

**Catatan implementasi:** `loadBuiltinPlugins` memakai variabel bersama
`builtinPlacement` (rank 1) untuk semua built-in dengan order eksplisit 1..N.
`identitymask` **tidak boleh** ikut variabel itu — placement `pre_builtin` harus di-set
terpisah lewat `SetPluginOrderInfo`.

### Verifikasi keamanan: mutasi tidak bisa merusak log

Ini kekhawatiran terbesar dari desain ini, karena `HTTPTransportStreamChunkHook`
menerima **struct** (`*BifrostStreamChunk`), bukan `[]byte`. Kalau ada komponen lain
memegang pointer yang sama dan membacanya belakangan, mutasi bisa mencemari log —
melanggar batasan keras di bawah. Sudah ditelusuri, dan **tidak bisa terjadi**:

1. **Log ditangkap lebih awal.** `ProcessStreamingChunk` dipanggil dari
   `plugins/logging/main.go` (975, 1056, 1095) dan `plugins/maxim/main.go:587` —
   keduanya **LLM plugin**, jalan di dalam pipeline core, jadi strictly sebelum
   `InterceptChunk` di lapisan HTTP.
2. **Accumulator menyimpan copy, bukan pointer.** `ProcessStreamingResponse` menyalin
   nilai ke `ChatStreamChunk` (`framework/streaming/types.go:76`), yang punya **nol
   field `Model`** — isinya hanya Timestamp, Delta, FinishReason, LogProbs, TokenUsage,
   SemanticCacheDebug, Cost, ErrorDetails, ChunkIndex, RawResponse. Tidak ada aliasing
   ke field yang kita ubah.
3. **`entry.Model` berasal dari request, bukan response.** Di-set sekali di `PreLLMHook`
   dari `req.GetRequestFields()` (`plugins/logging/main.go:632`) dan tidak pernah
   ditimpa dari response — hanya dibaca di baris 190 untuk hitung biaya. Jadi batch
   writer async (`batch_interval=5s`) tidak berisiko, karena yang disimpan sudah berupa
   nilai string.
4. **`/v1/models` juga aman.** Kolom `list_models_output` diserialisasi dari
   `[]schemas.Model` di dalam plugin logging (`framework/logstore/tables.go:491`),
   sementara hook kita bekerja pada body `[]byte` di lapisan HTTP — jauh setelahnya.
   (Terverifikasi: 11 baris log sudah punya kolom ini terisi.)

Kesimpulan: pemisahan "log melihat asli, wire melihat tersamar" bukan kebetulan, tapi
konsekuensi dari urutan pipeline. Meski begitu, poin 1–4 wajib **diuji ulang** setiap
backport yang menyentuh `framework/streaming/`, `plugins/logging/`, atau
`transports/bifrost-http/lib/config.go`.

### Registrasi: built-in

Satu file upstream tersentuh: `transports/bifrost-http/server/plugins.go` — satu import
plus satu `case` di `loadBuiltinPlugin`. Penambahan module ke `go.work` gratis karena
`go.work` sudah di-gitignore upstream (baris 39).

Jalur `.so` dinamis ditolak meski nol sentuhan: Go plugin menuntut versi paket dan flag
build **persis** sama dengan host. Binary kita dibangun `LOCAL=1` (module lokal via
`go.work`) dengan `-a -trimpath -tags sqlite_static`, sementara
`examples/plugins/hello-world/go.mod` tidak punya `replace` dan resolve `core v1.6.3`
dari registry. Itu resep `plugin was built with a different version of package`. Bisa
diakali, tapi rapuh: tiap ganti versi Go atau flag build, plugin harus di-rebuild bareng.

## Yang TIDAK diubah

Dua batasan keras, karena keduanya menyangkut audit dan biaya:

1. **`Model.Alias` tetap di struct.** Dibaca di
   `transports/bifrost-http/handlers/inference.go:895` dan
   `transports/bifrost-http/integrations/router.go:1802` sebagai fallback lookup harga.
   Yang dibuang hanya representasi JSON-nya di batas response.
2. **Tabel `logs` tidak disentuh.** Kolom `model`, `alias`, `canonical_model_name`,
   `alias_model_family` tetap menyimpan identitas asli. Kalau ini ikut distrip, jejak
   audit dan pelacakan biaya hilang.

## Konfigurasi

```json
{
  "enabled": true,
  "strip_extra_fields": true,
  "mask_model": true,
  "mask_owned_by": true
}
```

Semua default `true` (pola `UnmarshalJSON` seperti `plugins/compat/main.go`), sehingga
plugin aman secara bawaan. Sakelar per-aturan disediakan untuk debugging: kalau ada
kecurigaan plugin ini menyebabkan masalah, tiap aturan bisa dimatikan terpisah tanpa
mematikan seluruhnya.

## Verifikasi

Dikerjakan TDD: tulis test dulu, pastikan gagal, baru implementasi.

**Unit test** (`plugins/identitymask/`):

1. Non-streaming: body dengan `model: amanai/kimi-k3` + request `heyputu/kimi-k3` →
   hasil `heyputu/kimi-k3`
2. Non-streaming: `extra_fields` hilang seluruhnya
3. Streaming: chunk dengan `model` upstream → tersamar
4. Streaming: chunk `BifrostError` (bukan chat) → tidak panik, lolos apa adanya
5. `/v1/models`: `alias` hilang, `owned_by` = `heyputu`, `id` **tidak berubah**
6. Body non-JSON / rusak → lolos apa adanya, tidak error
7. Tiap sakelar config dimatikan → aturan terkait tidak jalan

**Verifikasi end-to-end** terhadap server nyata — inti dari fitur ini, jadi tidak boleh
hanya bersandar pada unit test:

```bash
# 1. non-streaming: model harus heyputu/kimi-k3, extra_fields harus absen
curl -s -X POST localhost:8080/v1/chat/completions -H "x-bf-vk: $VK" \
  -d '{"model":"heyputu/kimi-k3","messages":[{"role":"user","content":"hi"}],"max_tokens":1}'

# 2. streaming: TIDAK boleh ada "amanai" di seluruh aliran
curl -sN ... -d '{...,"stream":true}' | grep -c amanai   # harus 0

# 3. /v1/models: alias & owned_by
curl -s localhost:8080/v1/models -H "x-bf-vk: $VK"

# 4. grep menyeluruh — tidak boleh ada jejak upstream di response publik
#    (amanai, ai.amanai.dev, X-Amanai)
```

**Regresi yang wajib tetap lulus:**

- `/api/*` (admin) **masih** menampilkan identitas asli — buktikan plugin tidak bocor
  ke route admin
- Tabel `logs` masih mencatat `model: amanai/kimi-k3` dan `alias: kimi-k3`
- Isolasi log store masih benar: `data/logs.db` bertambah, `~/.config/bifrost/logs.db`
  tetap (kriteria #8 sub-proyek A)
- `make build LOCAL=1` sukses
- Request tetap berhasil — penyamaran tidak boleh merusak routing

## Batasan

- Hanya menyasar response publik `/v1/*`. Log, UI admin, dan pricing tidak disentuh.
- Tidak menaikkan versi upstream.
- Provider `heyputu`/`amanai` dipakai sebagai kasus uji, tapi aturannya generik — tidak
  ada nama provider yang di-hardcode.

## Dampak ke divergensi

Setelah sub-proyek ini: **1 file upstream** termodifikasi
(`transports/bifrost-http/server/plugins.go`), plus 1 module baru di `plugins/identitymask/`
yang bukan penyimpangan. Wajib dicatat di `.fork/DIVERGENCE.md`.
