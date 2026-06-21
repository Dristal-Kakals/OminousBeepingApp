#!/usr/bin/env bash
# Сборка GUI-приложения. По умолчанию — под текущую ОС.
# Передай GOOS первым аргументом для другой цели, например: ./build.sh windows
#
# На Windows подсистема ставится в "windowsgui" (-H windowsgui), чтобы при
# запуске не открывалось консольное окно — только GUI. На macOS/Linux к
# приложению консоль и так не привязывается, поэтому флаг не нужен.
set -euo pipefail

target="${1:-$(go env GOOS)}"
ldflags="-s -w"
out="ominousbeepingapp"

if [ "$target" = "windows" ]; then
	ldflags="$ldflags -H windowsgui"
	out="ominousbeepingapp.exe"
fi

echo "Сборка для GOOS=$target -> $out"
CGO_ENABLED=1 GOOS="$target" go build -ldflags "$ldflags" -o "$out" .
echo "OK: $out"
# Примечание: кросс-компиляция с cgo требует C-кросс-тулчейна для целевой ОС.
# Без него собирай build.sh на самой целевой платформе.
