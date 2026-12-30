#!/usr/bin/env bash
# Abre CraftEnCasa en Linux.
#   ./start.sh         ventana si hay escritorio; si no, terminal
#   ./start.sh --cli   siempre en la terminal
set -u
cd "$(dirname "$(readlink -f "$0")")" || exit 1

mode=gui
[ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] || mode=cli
for a in "$@"; do [ "$a" = "--cli" ] && mode=cli; done

window() { # si no se puede abrir la ventana, queda la terminal
  "$1" "${@:2}" && exit 0
  echo "La ventana se cerró con un error. También puedes usar: ./start.sh --cli"
  exit 1
}

if [ "$mode" = gui ] && [ -x ./craftencasa ]; then
  window ./craftencasa "$@"
fi
if [ -x ./craftencasa-cli ]; then
  exec ./craftencasa-cli "$@"
fi
if command -v go >/dev/null; then
  echo "Preparando la app (la primera vez puede tardar varios minutos)..."
  mkdir -p bin
  if [ "$mode" = gui ]; then
    go build -o bin/craftencasa ./cmd/craftencasa && window ./bin/craftencasa "$@"
    echo "No se pudo preparar la ventana (faltan gcc o librerías gráficas). Abriendo la terminal..."
  fi
  go build -o bin/craftencasa-cli ./cmd/craftencasa-cli && exec ./bin/craftencasa-cli "$@"
  exit 1
fi
echo "Aquí solo está el código fuente. Descarga la app lista para usar en:"
echo "  https://github.com/galleto/CraftEnCasa/releases"
exit 1
