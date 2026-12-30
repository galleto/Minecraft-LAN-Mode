<div align="center">

![Minecraft LAN Mode](docs/capturas/portada.png)

### ¿Quieres montar un servidor en casa para jugar con tus amigos? Aquí está la solución.

Abre la app, pulsa **Crear e iniciar** y listo: tus amigos entran desde la misma red.<br>
Sin configurar archivos, sin instalar Java y sin pagar un hosting.

[![Descargar](https://img.shields.io/github/v/release/galleto/Minecraft-LAN-Mode?label=descargar&color=3b7d26&style=for-the-badge)](https://github.com/galleto/Minecraft-LAN-Mode/releases/latest)
[![Compilación](https://img.shields.io/github/actions/workflow/status/galleto/Minecraft-LAN-Mode/compilar.yml?branch=main&label=pruebas&style=for-the-badge)](https://github.com/galleto/Minecraft-LAN-Mode/actions/workflows/compilar.yml)
[![Licencia MIT](https://img.shields.io/github/license/galleto/Minecraft-LAN-Mode?label=licencia&color=c98343&style=for-the-badge)](LICENSE)

[Descargar](#descargar) · [Empezar](#empieza-a-jugar) · [Ayuda](#tus-amigos-no-pueden-entrar) · [Seguridad](#seguridad)

</div>

![Panel de un servidor encendido con dos jugadores](docs/capturas/panel.png)

## Por qué usarla

| | |
|---|---|
| **Lista en minutos** | Descarga el servidor oficial y el Java que necesita cada versión. |
| **Para premium y no premium** | Tú decides quién puede entrar con un interruptor. |
| **Entrar es fácil** | La app te da la dirección: la copias, se la pasas a tus amigos y listo. |
| **Vanilla, Paper o Fabric** | Desde la 1.18.1 hasta la última versión, y puedes cambiar cuando quieras. |
| **Trae tu mundo** | Importa tu partida de un jugador con tu inventario y tu posición. |
| **Tu mundo, a salvo** | Copias de seguridad sin parar el juego, y también antes de cada cambio delicado. |
| **Todo a mano** | Consola en vivo, jugadores, admins, whitelist y ajustes en una sola ventana. |

## Descargar

| Sistema | Descarga |
|---|---|
| **Windows** 10 u 11, 64 bits | [Minecraft-LAN-Mode-Windows.exe](https://github.com/galleto/Minecraft-LAN-Mode/releases/latest/download/Minecraft-LAN-Mode-Windows.exe) |
| **Linux** de 64 bits, Intel o AMD | [Minecraft-LAN-Mode-Linux.tar.gz](https://github.com/galleto/Minecraft-LAN-Mode/releases/latest/download/Minecraft-LAN-Mode-Linux.tar.gz) |
| **macOS** 12 o posterior, Apple Silicon e Intel | [Minecraft-LAN-Mode-macOS.tar.gz](https://github.com/galleto/Minecraft-LAN-Mode/releases/latest/download/Minecraft-LAN-Mode-macOS.tar.gz) |

Solo la instala quien pone el servidor. Tus amigos únicamente necesitan Minecraft Java.

### Abrirla por primera vez

La app no lleva una firma de pago, así que Windows y macOS muestran un aviso. Despliega tu sistema para ver los pasos.

<details>
<summary><b>Windows</b></summary>

1. Haz doble clic en `Minecraft-LAN-Mode-Windows.exe`.
2. Si sale **"Windows protegió su PC"**, pulsa **Más información** y luego **Ejecutar de todas formas**.

Si no aparece esa opción, puede que tu equipo tenga activado el **Control inteligente de aplicaciones**, que bloquea programas sin firma. No te recomiendo desactivarlo solo por esta app: usa otro equipo como servidor.

**Si tu antivirus la marca como amenaza**, no lo desactives ni le des permiso. Comprueba que la descargaste de [Releases](https://github.com/galleto/Minecraft-LAN-Mode/releases/latest), que es la última versión, y [abre un issue](https://github.com/galleto/Minecraft-LAN-Mode/issues) con el nombre de la amenaza. A veces pasa con programas nuevos y sin firma, pero prefiero revisarlo.

</details>

<details>
<summary><b>macOS</b></summary>

1. Haz doble clic en el `.tar.gz` para descomprimirlo.
2. Abre la carpeta y haz doble clic en `start.command`. macOS lo bloqueará: cierra el aviso.
3. Ve a **Configuración del Sistema > Privacidad y seguridad**, baja hasta **Seguridad** y pulsa el botón para abrirlo de todos modos.
4. Confirma y escribe tu contraseña. Si macOS avisa también de `lanmode`, repite el paso 3.

Si prefieres la Terminal, este comando quita el aviso solo a esa carpeta (cambia la ruta si la guardaste en otro sitio):

```
xattr -dr com.apple.quarantine ~/Downloads/Minecraft-LAN-Mode
```

</details>

<details>
<summary><b>Linux</b></summary>

```
tar -xzf Minecraft-LAN-Mode-Linux.tar.gz
cd Minecraft-LAN-Mode
./start.sh
```

La ventana necesita una distribución de 2022 o posterior. Si no se abre, usa `./start.sh --cli`.

</details>

## Empieza a jugar

![Crear un servidor](docs/capturas/crear.png)

1. **Prepáralo.** Pulsa **Nuevo servidor**. Ya viene todo elegido; cambia solo lo que quieras.
2. **Créalo.** Lee y acepta la EULA de Minecraft, y pulsa **Crear e iniciar**.
3. **Avisa a tus amigos.** Pulsa **Copiar** y pásales la dirección. Con la misma versión de Minecraft Java, entran en **Multijugador > Conexión directa** y la pegan.
4. **Entra tú también**, desde el mismo equipo, con la dirección `localhost` del panel.

Al cerrar la app, el mundo se guarda y el servidor se apaga.

## Más capturas

| Consola en vivo | Copias de seguridad |
|---|---|
| ![Consola del servidor](docs/capturas/consola.png) | ![Copias de seguridad](docs/capturas/copias.png) |

### ¿Prefieres la terminal?

En Linux y macOS puedes manejarlo todo sin ventana, con las flechas y Enter: `./start.sh --cli` o `./start.command --cli`.

![Menú de la terminal](docs/capturas/terminal.png)

## ¿Tus amigos no pueden entrar?

| Revisa | Qué hacer |
|---|---|
| **La red** | Todos deben estar en el mismo WiFi o router. Las redes de invitados suelen aislar los equipos. |
| **La versión** | La del juego debe ser la misma que la del servidor. |
| **El firewall** | Si la app avisa de que bloquea la entrada, pulsa **Dejar entrar a mis amigos**. Abre solo ese puerto y solo para tu red local. |
| **La VPN** | Apágala en el equipo del servidor y en el de tu amigo. |
| **La cuenta** | Si sale "Failed to verify username" o "sesión no válida", activa **Permitir no premium** en Ajustes. |

¿Sigue sin funcionar? [Abre un issue](https://github.com/galleto/Minecraft-LAN-Mode/issues) y cuenta qué sistema usas y qué mensaje aparece.

## Seguridad

- **Solo en tu red.** La app no abre puertos del router ni publica el servidor en internet.
- **Descargas oficiales.** El servidor y Java vienen de sus sitios oficiales y se verifican antes de usarse.
- **Modo no premium.** Viene activado: cualquiera en tu red puede entrar con cualquier nombre, incluso el de un admin. Úsalo solo en casa.
- **Cambiar entre premium y no premium** cambia la identidad de los jugadores, que pueden perder su inventario en ese mundo. La app avisa y hace una copia antes.
- **Sin launchers.** No incluye ni descarga el juego.

## Tus archivos

Servidores, mundos, copias y Java se guardan en la carpeta `MinecraftLANMode` de tu usuario. Para desinstalar, borra la app. Borra también esa carpeta **solo si ya no quieres tus mundos**. Si diste permiso en el firewall, esa regla se quita aparte.

## Para desarrolladores

Hecha en [Go](https://go.dev) con [Fyne](https://fyne.io) para la ventana y [Bubble Tea](https://github.com/charmbracelet/bubbletea) para la terminal; las dos usan la misma lógica. Con Go, un compilador de C y las [librerías que pide Fyne](https://docs.fyne.io/started/), `./start.sh` o `./start.command` compilan y abren la app.

## Licencia

Código con licencia [MIT](LICENSE), por **Galleto** ([GitHub](https://github.com/galleto) · [Instagram](https://www.instagram.com/nosoygael01/)). La fuente Nunito usa la [SIL OFL](internal/gui/fuentes/OFL.txt) y las licencias de las librerías van en cada Release.

<sub>Proyecto de aficionados. No es un producto oficial de Minecraft ni está aprobado por Mojang o Microsoft, ni relacionado con ellos.</sub>
