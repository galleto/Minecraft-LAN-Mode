#!/bin/bash
# Abre CraftEnCasa en macOS (doble clic, o ./start.command --cli).
cd "$(dirname "$0")" || exit 1

mode=gui
for a in "$@"; do [ "$a" = "--cli" ] && mode=cli; done

# La app de verdad es CraftEnCasa.app: se abre sin dejar la terminal ocupada.
if [ "$mode" = gui ] && [ -d ./CraftEnCasa.app ]; then
  open ./CraftEnCasa.app --args "$@" && exit 0
fi

window() { # si no se puede abrir la ventana, queda la terminal
  "$1" "${@:2}" && exit 0
  echo "La ventana se cerró con un error. También puedes usar: ./start.command --cli"
  exit 1
}

if [ -x ./craftencasa-cli ]; then
  exec ./craftencasa-cli "$@"
fi
if command -v go >/dev/null; then
  echo "Preparando la app (la primera vez puede tardar varios minutos)..."
  mkdir -p bin
  if [ "$mode" = gui ]; then
    go build -o bin/craftencasa ./cmd/craftencasa && window ./bin/craftencasa "$@"
    echo "No se pudo preparar la ventana (¿falta Xcode?). Abriendo la terminal..."
  fi
  go build -o bin/craftencasa-cli ./cmd/craftencasa-cli && exec ./bin/craftencasa-cli "$@"
  exit 1
fi
echo "Aquí solo está el código fuente. Descarga la app lista para usar en:"
echo "  https://github.com/galleto/CraftEnCasa/releases"
exit 1
