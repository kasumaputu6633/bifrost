#!/usr/bin/env bash
# upstream-diff.sh — analisis backport: apa yang berubah di upstream, dan
# apakah itu menabrak file yang sudah kita simpangkan.
#
# Inti dari backport "selektif": tanpa deteksi tabrakan, kita cuma menebak.
#
# Pakai:
#   .fork/tools/upstream-diff.sh <ref-lama> <ref-baru> [path...]
#
# Contoh:
#   .fork/tools/upstream-diff.sh transports/v1.6.3 transports/v1.6.8
#   .fork/tools/upstream-diff.sh transports/v1.6.3 transports/v1.6.8 core/
#
# Keluaran 3 daftar:
#   1. AMAN       — upstream ubah, kita tidak. Cherry-pick relatif aman.
#   2. TABRAKAN   — upstream ubah DAN kita ubah. WAJIB review manual.
#   3. MILIK KITA — kita ubah, upstream tidak menyentuh. Tidak terpengaruh.

set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "$REPO_ROOT"

FORK_BASE_REF="${FORK_BASE_REF:-fork-base}"
WORK_REF="${WORK_REF:-main}"

if [ $# -lt 2 ]; then
	sed -n '2,20p' "$0" | sed 's/^# \{0,1\}//'
	exit 1
fi

OLD_REF="$1"
NEW_REF="$2"
shift 2
PATHS=("$@")

die() { printf 'error: %s\n' "$1" >&2; exit 1; }

# Annotated tag: rev-parse mengembalikan SHA objek tag, bukan commit.
# Suffix ^{commit} wajib, kalau tidak perbandingan SHA menyesatkan.
resolve() {
	git rev-parse --verify --quiet "$1^{commit}" \
		|| die "ref tidak ditemukan: $1 (sudah 'git fetch upstream --tags'?)"
}

OLD_SHA="$(resolve "$OLD_REF")"
NEW_SHA="$(resolve "$NEW_REF")"
BASE_SHA="$(resolve "$FORK_BASE_REF")"
WORK_SHA="$(resolve "$WORK_REF")"

printf '=== KONTEKS ===\n'
printf '  upstream : %s (%.9s) -> %s (%.9s)\n' "$OLD_REF" "$OLD_SHA" "$NEW_REF" "$NEW_SHA"
printf '  fork     : %s (%.9s) -> %s (%.9s)\n' "$FORK_BASE_REF" "$BASE_SHA" "$WORK_REF" "$WORK_SHA"
if [ ${#PATHS[@]} -gt 0 ]; then
	printf '  filter   : %s\n' "${PATHS[*]}"
fi
printf '\n'

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

# File yang diubah UPSTREAM dalam rentang versi.
if [ ${#PATHS[@]} -gt 0 ]; then
	git diff --name-only "$OLD_SHA" "$NEW_SHA" -- "${PATHS[@]}"
else
	git diff --name-only "$OLD_SHA" "$NEW_SHA"
fi | LC_ALL=C sort -u >"$TMP/upstream.txt"

# File yang KITA ubah sejak fork base. Ini gunanya penanda fork-base:
# tanpa titik referensi tetap, pertanyaan "apa yang sudah kuubah?" tak terjawab.
if [ ${#PATHS[@]} -gt 0 ]; then
	git diff --name-only "$BASE_SHA" "$WORK_SHA" -- "${PATHS[@]}"
else
	git diff --name-only "$BASE_SHA" "$WORK_SHA"
fi | LC_ALL=C sort -u >"$TMP/ours.txt"

# Artefak .fork/ bukan bagian dari upstream — buang dari perbandingan
# supaya tidak mengaburkan sinyal tabrakan.
grep -v '^\.fork/' "$TMP/ours.txt" >"$TMP/ours-filtered.txt" || true
mv "$TMP/ours-filtered.txt" "$TMP/ours.txt"

LC_ALL=C comm -23 "$TMP/upstream.txt" "$TMP/ours.txt" >"$TMP/safe.txt"
LC_ALL=C comm -12 "$TMP/upstream.txt" "$TMP/ours.txt" >"$TMP/conflict.txt"
LC_ALL=C comm -13 "$TMP/upstream.txt" "$TMP/ours.txt" >"$TMP/only-ours.txt"

count() { wc -l <"$1" | tr -d ' '; }

printf '=== 1. AMAN — upstream ubah, kita tidak (%s file) ===\n' "$(count "$TMP/safe.txt")"
if [ -s "$TMP/safe.txt" ]; then sed 's/^/  /' "$TMP/safe.txt"; else printf '  (tidak ada)\n'; fi

printf '\n=== 2. TABRAKAN — WAJIB review manual (%s file) ===\n' "$(count "$TMP/conflict.txt")"
if [ -s "$TMP/conflict.txt" ]; then
	sed 's/^/  ! /' "$TMP/conflict.txt"
	printf '\n  Lihat perubahan upstream pada file tertentu:\n'
	printf '    git diff %s %s -- <file>\n' "$OLD_REF" "$NEW_REF"
	printf '  Lihat perubahan kita:\n'
	printf '    git diff %s %s -- <file>\n' "$FORK_BASE_REF" "$WORK_REF"
else
	printf '  (tidak ada — semua perubahan upstream aman)\n'
fi

printf '\n=== 3. MILIK KITA — upstream tidak menyentuh (%s file) ===\n' "$(count "$TMP/only-ours.txt")"
if [ -s "$TMP/only-ours.txt" ]; then sed 's/^/  /' "$TMP/only-ours.txt"; else printf '  (tidak ada)\n'; fi

printf '\n=== COMMIT UPSTREAM DI RENTANG INI ===\n'
if [ ${#PATHS[@]} -gt 0 ]; then
	git log --oneline --no-decorate "$OLD_SHA..$NEW_SHA" -- "${PATHS[@]}" | sed 's/^/  /'
else
	git log --oneline --no-decorate "$OLD_SHA..$NEW_SHA" | sed 's/^/  /'
fi

printf '\nLangkah berikutnya: adopsi -> verifikasi (make build LOCAL=1) -> catat di .fork/BACKPORT.md\n'
