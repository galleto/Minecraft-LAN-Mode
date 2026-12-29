#!/bin/bash
# Abre Minecraft LAN Mode en macOS (doble clic, o ./start.command --cli).
cd "$(dirname "$0")" || exit 1

mode=gui
for a in "$@"; do [ "$a" = "--cli" ] && mode=cli; done

window() { # si no se puede abrir la ventana, queda la terminal
  "$1" "${@:2}" && exit 0
  echo "La ventana se cerró con un error. También puedes usar: ./start.command --cli"
  exit 1
}

if [ "$mode" = gui ] && [ -x ./lanmode ]; then
  window ./lanmode "$@"
fi
if [ -x ./lanmode-cli ]; then
  exec ./lanmode-cli "$@"
fi
if command -v go >/dev/null; then
  echo "Preparando la app (la primera vez puede tardar varios minutos)..."
  mkdir -p bin
  if [ "$mode" = gui ]; then
    go build -o bin/lanmode ./cmd/lanmode && window ./bin/lanmode "$@"
    echo "No se pudo preparar la ventana (¿falta Xcode?). Abriendo la terminal..."
  fi
  go build -o bin/lanmode-cli ./cmd/lanmode-cli && exec ./bin/lanmode-cli "$@"
  exit 1
fi
echo "Aquí solo está el código fuente. Descarga la app lista para usar en:"
echo "  https://github.com/galleto/Minecraft-LAN-Mode/releases"
exit 1
