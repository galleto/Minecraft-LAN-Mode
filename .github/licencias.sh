#!/usr/bin/env bash
# Reúne las licencias de las librerías que van dentro de la app.
set -euo pipefail
echo "CraftEnCasa incluye estas librerías. Gracias a quienes las hacen."
for os in linux windows darwin; do
  GOOS=$os CGO_ENABLED=1 go list -e -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/craftencasa ./cmd/craftencasa-cli
done | sort -u | while IFS='|' read -r modulo version carpeta; do
  [ -n "$modulo" ] || continue
  printf '\n\n======== %s %s ========\n\n' "$modulo" "$version"
  find "$carpeta" -maxdepth 1 -type f \( -iname 'licen[sc]e*' -o -iname 'copying*' -o -iname 'notice*' \) | sort | while read -r f; do cat "$f"; echo; done
done
printf '\n\n======== Fuente Nunito ========\n\n'
cat internal/gui/fuentes/OFL.txt
printf '\n\n======== Go ========\n\n'
cat "$(go env GOROOT)/LICENSE" 2>/dev/null || echo "https://go.dev/LICENSE"
