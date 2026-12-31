#!/usr/bin/env bash
# Abre CraftEnCasa en Linux.
#   ./start.sh         ventana si hay escritorio; si no, terminal
#   ./start.sh --cli   siempre en la terminal
#   ./start.sh --menu  agrega CraftEnCasa al menú de aplicaciones
set -u
cd "$(dirname "$(readlink -f "$0")")" || exit 1

if [ "${1:-}" = "--menu" ]; then
  icon="$PWD/icono.png"
  [ -f "$icon" ] || icon="$PWD/cmd/craftencasa/recursos/icono.png"
  dir="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
  mkdir -p "$dir" && cat > "$dir/craftencasa.desktop" <<EOF || exit 1
[Desktop Entry]
Type=Application
Name=CraftEnCasa
Comment=Tu servidor de Minecraft en casa
Exec="$PWD/start.sh"
Icon=$icon
Terminal=false
Categories=Game;
StartupWMClass=io.github.galleto.minecraft-lan-mode
EOF
  echo "Listo: busca CraftEnCasa en el menú de aplicaciones. Si mueves esta carpeta, repite ./start.sh --menu"
  exit 0
fi

mode=gui
[ -n "${DISPLAY:-}${WAYLAND_DISPLAY:-}" ] || mode=cli
for a in "$@"; do [ "$a" = "--cli" ] && mode=cli; done

# La ventana queda aparte: se puede cerrar la terminal sin apagar los servidores.
window() {
  local log="${XDG_CACHE_HOME:-$HOME/.cache}/craftencasa.log" pid
  mkdir -p "$(dirname "$log")"
  if command -v setsid >/dev/null; then
    setsid "$@" </dev/null >"$log" 2>&1 &
  else
    nohup "$@" </dev/null >"$log" 2>&1 &
  fi
  pid=$!
  for _ in $(seq 25); do # si falla al abrir, lo hace enseguida
    sleep 0.1
    kill -0 "$pid" 2>/dev/null && continue
    wait "$pid" && exit 0
    cat "$log"
    break
  done
  kill -0 "$pid" 2>/dev/null && exit 0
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
