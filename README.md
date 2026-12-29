# Minecraft LAN Mode

**by Galleto**

Crea un servidor de Minecraft Java en tu casa en pocos clics, para jugar con tus amigos en la misma red. Tú abres la app y pulsas **Crear e iniciar**; tus amigos entran desde **Multijugador**.

![Panel de un servidor encendido con dos jugadores](docs/capturas/panel.png)

## Descargar

Elige tu sistema en la [página de descargas](https://github.com/galleto/Minecraft-LAN-Mode/releases/latest):

| Sistema | Archivo |
|---|---|
| Windows 10 u 11 (64 bits) | `Minecraft-LAN-Mode-Windows.exe` |
| Linux (64 bits, Intel o AMD) | `Minecraft-LAN-Mode-Linux.tar.gz` |
| macOS 12 o posterior (Apple Silicon e Intel) | `Minecraft-LAN-Mode-macOS.tar.gz` |

Solo la necesita quien pone el servidor. No hay que instalar Java: la app descarga el que pide cada versión. La primera vez necesitas internet.

## Abrir la app

La app no lleva una firma de pago, así que Windows y macOS avisan la primera vez. Descárgala solo desde este repositorio.

### Windows

1. Haz doble clic en `Minecraft-LAN-Mode-Windows.exe`.
2. Si sale **"Windows protegió su PC"**, pulsa **Más información** y luego **Ejecutar de todas formas**.

Si no aparece esa opción, puede que tu equipo tenga activado el **Control inteligente de aplicaciones**, que bloquea programas sin firma. No te recomiendo desactivarlo solo por esta app: usa otro equipo como servidor.

### macOS

1. Haz doble clic en el `.tar.gz` para descomprimirlo.
2. Abre la carpeta y haz doble clic en `start.command`. macOS lo bloqueará: cierra el aviso.
3. Ve a **Configuración del Sistema > Privacidad y seguridad**, baja hasta **Seguridad** y pulsa el botón para abrirlo de todos modos.
4. Confirma y escribe tu contraseña. Si macOS avisa también de `lanmode`, repite el paso 3.

Si prefieres la Terminal, este comando quita el aviso solo a esa carpeta (cambia la ruta si la guardaste en otro sitio):

```
xattr -dr com.apple.quarantine ~/Downloads/Minecraft-LAN-Mode
```

### Linux

```
tar -xzf Minecraft-LAN-Mode-Linux.tar.gz
cd Minecraft-LAN-Mode
./start.sh
```

La ventana necesita una distribución de 2022 o posterior. Si no se abre, usa la terminal con `./start.sh --cli`.

## Jugar

1. Pulsa **Nuevo servidor**. Ya viene todo elegido; cambia solo lo que quieras.
2. Lee y acepta la EULA de Minecraft, y pulsa **Crear e iniciar**.
3. Tus amigos abren **la misma versión** de Minecraft Java y entran en **Multijugador**. El servidor debería aparecerles ahí.
4. Si no aparece, que usen **Conexión directa** con la dirección que muestra la app.
5. Tú, en el mismo equipo, puedes entrar con la dirección `localhost` que aparece debajo.

Al cerrar la app, los servidores guardan el mundo y se apagan.

![Crear un servidor](docs/capturas/crear.png)

## Qué puedes hacer

- **Elegir el tipo:** Vanilla, Paper (más fluido, usa plugins) o Fabric (preparado para mods).
- **Elegir la versión** sin saberte los números, desde la 1.18.1, y cambiarla después con copia del mundo.
- **Traer tu mundo** de un jugador, desde una carpeta o un `.zip`, con tu inventario y tu posición.
- **Copias de seguridad** sin parar el juego, y restaurarlas cuando quieras.
- **Jugadores:** expulsar, bloquear, hacer admin y usar la whitelist.
- **Consola en vivo**, también en una ventana aparte.

![Consola del servidor](docs/capturas/consola.png)

![Copias de seguridad](docs/capturas/copias.png)

### Modo terminal

En Linux y macOS todo se puede hacer también sin ventana, con flechas y Enter:

```
./start.sh --cli         # Linux
./start.command --cli    # macOS
```

![Menú de la terminal](docs/capturas/terminal.png)

## Mis amigos no pueden entrar

- **Misma red:** todos deben estar en el mismo WiFi o router. Las redes de invitados suelen aislar los equipos.
- **Misma versión:** la del juego debe coincidir con la del servidor.
- **Firewall:** si la app avisa de que bloquea el puerto, pulsa el botón para permitirlo. Solo abre ese puerto y solo para tu red local.
- **VPN:** apágala en el equipo del servidor y en el de tu amigo.
- **"Failed to verify username" o sesión no válida:** activa **Permitir no premium** en Ajustes.

## Seguridad

- La app no abre puertos del router ni publica el servidor en internet.
- Con **Permitir no premium**, que viene activado, cualquiera en tu red puede entrar con cualquier nombre, incluso el de un admin. Úsalo solo en casa.
- Cambiar entre premium y no premium cambia la identidad de los jugadores y pueden perder su inventario en ese mundo. La app avisa y hace una copia antes.
- Los servidores y Java se descargan de sus sitios oficiales y se verifican.
- No incluye ni descarga el juego ni ningún launcher.

## Dónde se guarda todo

En la carpeta `MinecraftLANMode` de tu usuario: servidores, mundos, copias y Java. Para desinstalar, borra la app y, **si ya no quieres tus mundos**, también esa carpeta. Si permitiste el puerto en el firewall, esa regla se quita aparte.

## Compilar desde el código

Necesitas [Go](https://go.dev/dl/) y, para la ventana, un compilador de C y las [librerías que pide Fyne](https://docs.fyne.io/started/). Después, `./start.sh` o `./start.command` compilan y abren la app.

## Licencia

[MIT](LICENSE). Las licencias de las librerías incluidas están en cada Release.

Proyecto de aficionados. No es un producto oficial de Minecraft ni está aprobado por Mojang o Microsoft, ni relacionado con ellos.
