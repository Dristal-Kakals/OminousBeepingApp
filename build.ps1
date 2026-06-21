# Сборка GUI-приложения без консольного окна (Windows).
#   -H windowsgui  — подсистема Windows GUI: терминал не открывается
#   -s -w          — убрать отладочную инфу, бинарник меньше
$ErrorActionPreference = "Stop"
$env:CGO_ENABLED = "1"
go build -ldflags "-s -w -H windowsgui" -o ominousbeepingapp.exe .
if ($LASTEXITCODE -eq 0) { Write-Host "OK: ominousbeepingapp.exe" }
