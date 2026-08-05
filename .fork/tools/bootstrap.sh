#!/usr/bin/env bash
# bootstrap.sh — setup ulang hal-hal yang TIDAK ikut ter-clone.
#
# Idempoten: aman dijalankan berkali-kali.
#
# Kenapa perlu: artefak lokal (.npm-cache/, data/) di-ignore lewat
# .git/info/exclude, bukan .gitignore. Alasannya .gitignore itu file upstream —
# mengeditnya menciptakan permukaan konflik baru tiap backport, dan konflik
# paling sering muncul tepat di akhir file tempat kedua pihak menambah baris.
# Konsekuensinya .git/info/exclude tidak ikut ter-clone, jadi perlu script ini.
#
# Pakai:  .fork/tools/bootstrap.sh
#
# Catatan: folder ini bernama tools/, bukan bin/. Pola `**/bin` di .gitignore
# upstream (baris 34) akan menelan .fork/bin/ sehingga script-nya tidak bisa
# di-commit.

set -euo pipefail

REPO_ROOT="$(git rev-parse --show-toplevel)"
cd "$REPO_ROOT"

EXCLUDE_FILE="$(git rev-parse --git-dir)/info/exclude"
mkdir -p "$(dirname "$EXCLUDE_FILE")"
touch "$EXCLUDE_FILE"

# Artefak lokal & spesifik mesin — bukan sesuatu yang layak diversikan.
#
# `.fork/tmp/` sengaja TIDAK didaftarkan: pola `tmp/` di .gitignore upstream
# (baris 30) sudah mencakupnya.
ENTRIES=(
	".npm-cache/"   # workaround: ~/.npm punya file root-owned
	"data/"         # app-dir lokal; berisi config.db (API keys) + logs.db
)

added=0
for entry in "${ENTRIES[@]}"; do
	# Cocokkan baris utuh, supaya "data/" tidak dianggap sudah ada
	# hanya karena ada baris lain yang memuat substring "data/".
	if grep -qxF "$entry" "$EXCLUDE_FILE"; then
		printf '  = %s (sudah ada)\n' "$entry"
	else
		printf '%s\n' "$entry" >>"$EXCLUDE_FILE"
		printf '  + %s\n' "$entry"
		added=$((added + 1))
	fi
done

printf '\n%d entri ditambahkan ke %s\n' "$added" "$EXCLUDE_FILE"

# Peringatan kalau remote push belum dinetralkan.
push_url="$(git remote get-url --push upstream 2>/dev/null || echo '')"
case "$push_url" in
	*github.com*)
		printf '\n[!] remote push masih mengarah ke %s\n' "$push_url"
		printf '    netralkan: git remote set-url --push upstream no-push-read-only\n'
		;;
esac

printf '\nSelesai.\n'
