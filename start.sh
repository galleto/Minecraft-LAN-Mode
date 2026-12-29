#!/usr/bin/env bash
# Abre Minecraft LAN Mode en Linux.
#   ./start.sh         ventana si hay escritorio; si no, terminal
#   ./start.sh --cli   siempre en la terminal
set -u
cd "$(dirname "$(readlink -f "$0")")" || exit 1

mode=gui
[ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] || mode=cli
for a in "$@"; do [ "$a" = "--cli" ] && mode=cli; done

if [ "$mode" = gui ] && [ -x ./lanmode ]; then
  exec ./lanmode "$@"
fi
if [ -x ./lanmode-cli ]; then
  exec ./lanmode-cli "$@"
fi
if command -v go >/dev/null; then
  echo "Preparando la app (solo tarda la primera vez)..."
  mkdir -p bin && go build -o bin/lanmode-cli ./cmd/lanmode-cli && exec ./bin/lanmode-cli "$@"
  exit 1
fi
echo "Aquí solo está el código fuente. Descarga la app lista para usar en:"
echo "  https://github.com/galleto/Minecraft-LAN-Mode/releases"
exit 1
