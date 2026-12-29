#!/bin/bash
# Abre Minecraft LAN Mode en macOS (doble clic, o ./start.command --cli).
cd "$(dirname "$0")" || exit 1

mode=gui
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
