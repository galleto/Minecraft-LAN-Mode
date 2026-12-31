<div align="center">

![CraftEnCasa](docs/capturas/portada.png)

### ¿Quieres montar un servidor en casa para jugar con tus amigos? Aquí está la solución.

Abre la app, pulsa **Crear e iniciar** y listo: tus amigos entran desde la misma red.<br>
Sin configurar archivos, sin instalar Java y sin pagar un hosting.

<sub>Antes se llamaba Minecraft LAN Mode. Si ya la usabas, tus servidores siguen ahí.</sub>

[![Descargar](https://img.shields.io/github/v/release/galleto/CraftEnCasa?label=descargar&color=3b7d26&style=for-the-badge)](https://github.com/galleto/CraftEnCasa/releases/latest)
[![Compilación](https://img.shields.io/github/actions/workflow/status/galleto/CraftEnCasa/compilar.yml?branch=main&label=pruebas&style=for-the-badge)](https://github.com/galleto/CraftEnCasa/actions/workflows/compilar.yml)
[![Licencia MIT](https://img.shields.io/github/license/galleto/CraftEnCasa?label=licencia&color=c98343&style=for-the-badge)](LICENSE)

[Descargar](#descargar) · [Empezar](#empieza-a-jugar) · [Ayuda](#tus-amigos-no-pueden-entrar) · [Seguridad](#seguridad)

</div>

![Panel de un servidor encendido con dos jugadores](docs/capturas/panel.png)

## Por qué usarla

| | |
|---|---|
| **Lista en minutos** | Descarga el servidor oficial y el Java que necesita cada versión. |
| **Para premium y no premium** | Tú decides quién puede entrar con un interruptor. |
| **Entrar es fácil** | La app te da la dirección: la copias, se la pasas a tus amigos y listo. |
| **También desde el celular** | Haz un servidor solo de Bedrock, o junta en el mismo mundo a los de Java con celulares, tablets y Minecraft para Windows. |
| **Normal, con plugins o con mods** | Vanilla, Paper, Purpur, Fabric, NeoForge, Forge, Quilt y Arclight. Puedes cambiar de tipo cuando quieras. |
| **Trae tu mundo** | Importa tu partida de un jugador con tu inventario y tu posición. |
| **Tu mundo, a salvo** | Copias de seguridad sin parar el juego, y también antes de cada cambio delicado. |
| **Todo a mano** | Consola en vivo, jugadores, admins, whitelist y ajustes en una sola ventana. |

## Descargar

| Sistema | Descarga |
|---|---|
| **Windows** 10 u 11, 64 bits | [CraftEnCasa-Windows.exe](https://github.com/galleto/CraftEnCasa/releases/latest/download/CraftEnCasa-Windows.exe) |
| **Linux** de 64 bits, Intel o AMD | [CraftEnCasa-Linux.tar.gz](https://github.com/galleto/CraftEnCasa/releases/latest/download/CraftEnCasa-Linux.tar.gz) |
| **macOS** 12 o posterior, Apple Silicon e Intel | [CraftEnCasa-macOS.tar.gz](https://github.com/galleto/CraftEnCasa/releases/latest/download/CraftEnCasa-macOS.tar.gz) |

Solo la instala quien pone el servidor. Tus amigos únicamente necesitan Minecraft.

### Abrirla por primera vez

La app no lleva una firma de pago, así que Windows y macOS muestran un aviso. Despliega tu sistema para ver los pasos.

<details>
<summary><b>Windows</b></summary>

1. Haz doble clic en `CraftEnCasa-Windows.exe`.
2. Si sale **"Windows protegió su PC"**, pulsa **Más información** y luego **Ejecutar de todas formas**.

Si no aparece esa opción, puede que tu equipo tenga activado el **Control inteligente de aplicaciones**, que bloquea programas sin firma. No te recomiendo desactivarlo solo por esta app: usa otro equipo como servidor.

**Si tu antivirus la marca como amenaza**, no lo desactives ni le des permiso. Comprueba que la descargaste de [Releases](https://github.com/galleto/CraftEnCasa/releases/latest), que es la última versión, y [abre un issue](https://github.com/galleto/CraftEnCasa/issues) con el nombre de la amenaza. A veces pasa con programas nuevos y sin firma, pero prefiero revisarlo.

</details>

<details>
<summary><b>macOS</b></summary>

1. Haz doble clic en el `.tar.gz` para descomprimirlo.
2. Abre la carpeta y haz doble clic en `CraftEnCasa`. macOS lo bloqueará: cierra el aviso.
3. Ve a **Configuración del Sistema > Privacidad y seguridad**, baja hasta **Seguridad** y pulsa el botón para abrirlo de todos modos.
4. Confirma y escribe tu contraseña.

Si prefieres la Terminal, este comando quita el aviso solo a esa carpeta (cambia la ruta si la guardaste en otro sitio):

```
xattr -dr com.apple.quarantine ~/Downloads/CraftEnCasa
```

</details>

<details>
<summary><b>Linux</b></summary>

```
tar -xzf CraftEnCasa-Linux.tar.gz
cd CraftEnCasa
./start.sh
```

Puedes cerrar la terminal: la ventana sigue abierta. Para abrirla sin terminal la próxima vez, `./start.sh --menu` la agrega al menú de aplicaciones.

La ventana necesita una distribución de 2022 o posterior. Si no se abre, usa `./start.sh --cli`.

</details>

## Empieza a jugar

![Crear un servidor](docs/capturas/crear.png)

1. **Prepáralo.** Pulsa **Nuevo servidor** y elige si juegas en **Java** o **Bedrock**. Lo demás ya viene elegido; cambia solo lo que quieras.
2. **Créalo.** Lee y acepta la EULA de Minecraft, y pulsa **Crear e iniciar**.
3. **Avisa a tus amigos.** Pulsa **Copiar** y pásales la dirección. Con la misma versión de Minecraft Java, entran en **Multijugador > Conexión directa** y la pegan.
4. **Entra tú también**, desde el mismo equipo, con la dirección `localhost` del panel.

Al cerrar la app, el mundo se guarda y el servidor se apaga.

## Jugar desde el celular (Bedrock)

1. **Servidor nuevo:** elige según quién va a jugar.
   - **Solo Bedrock:** elige **Bedrock**. Usa el [servidor oficial de Mojang](https://www.minecraft.net/download/server/bedrock), que se actualiza solo al iniciar. Funciona en Windows y Linux; Mojang no lo hace para Mac.
   - **Java y Bedrock juntos:** activa además la pregunta de si entran los otros. Funciona también en Mac.
2. **Servidor de Java que ya tienes:** apágalo y pulsa **Dejarlos entrar** en el panel. Si es Vanilla, la app lo pasa a Paper y conserva el mundo. Necesita Minecraft 1.20.5 o más reciente y, por ahora, no funciona con Fabric.
3. En el celular, la tablet o Minecraft para Windows: **Jugar > Servidores > Agregar servidor**. Escribe la dirección y el puerto que muestra el panel.

Entran con su cuenta de Microsoft, sin comprar Java. Para juntarlos con los de Java, la app instala [Geyser y Floodgate](https://geysermc.org), dos plugins gratuitos, y los mantiene al día; ahí su nombre lleva un punto delante.

Un mundo solo de Bedrock no se puede pasar después a Java, ni al revés, y todavía no se pueden importar mundos de Bedrock. No pueden usar mods que haya que instalar en el juego. **Xbox, PlayStation y Switch** no dejan escribir una dirección: necesitan [otra app que les muestre el servidor](https://geysermc.org/wiki/geyser/using-geyser-with-consoles/).

## Elige cómo quieres jugar

| Quiero… | Tipo de servidor | Mis amigos |
|---|---|---|
| **Minecraft normal** | Vanilla, desde la 1.7.10, y snapshots recientes | Entran con su Minecraft tal cual |
| **Plugins** | Paper (recomendado) o Purpur | Entran con su Minecraft tal cual |
| **Mods** | Fabric (recomendado), NeoForge, Forge o Quilt | Suelen necesitar los mismos mods |
| **Un modpack** | El que pida el modpack | Instalan el mismo modpack |
| **Plugins y mods** | Arclight, para quien ya sabe | Suelen necesitar los mismos mods |

Solo se descarga lo que elijas. Cada tipo tiene sus propias versiones: la app te enseña las que hay.

Spigot no aparece porque no publica un servidor listo para descargar, pero Paper y Purpur usan sus plugins. Glowstone tampoco: no saca versiones desde 2021.

> Las versiones anteriores a la 1.18.1 ya no tienen mantenimiento. La app usa las que llevan el arreglo de seguridad de Log4j; aun así, juega solo con gente de confianza.

## Plugins, mods y modpacks

![Plugins de un servidor](docs/capturas/plugins.png)

- **Al crear el servidor:** pulsa **Elegir plugins** o **Elegir mods**, marca los que quieras y se instalan al iniciar, con lo que necesiten.
- **Después:** con el servidor apagado, abre la pestaña **Plugins** o **Mods** para añadir, apagar, actualizar o quitar.
- **Con tu propio `.jar`:** súbelo en esa pestaña o arrástralo a la ventana. Si estás creando el servidor, usa **Crear sin iniciar**.

**¿Tus amigos necesitan los mismos mods?** La pestaña **Mods** te dice cuáles y los junta en un archivo para pasárselo: un `.mrpack`, que Prism Launcher y Modrinth App instalan solos, y un `.zip` con los pasos para cualquier otro launcher. Si a alguien le falta un mod obligatorio, Minecraft no lo deja entrar.

![Mods del servidor y lo que necesitan los amigos](docs/capturas/mods.png)

**¿Mods y celulares a la vez?** Se puede con Fabric o NeoForge, en la versión de Minecraft que pide Geyser. En Bedrock no se pueden instalar mods de Java, así que ahí la app solo ofrece los que funcionan en el servidor.

El catálogo es [Modrinth](https://modrinth.com) y solo enseña lo que tiene versión para tu servidor. Los plugins y mods los hacen otras personas: instala solo los que conozcas o en los que confíes. Los que solo están en CurseForge hay que bajarlos aparte y subir el `.jar`.

## Cómo se verá tu servidor

Antes de crearlo, o después en **Ajustes**, puedes ponerle un mensaje con colores y un icono, con una vista previa de la lista de Multijugador.

![Vista previa del servidor en Multijugador](docs/capturas/aspecto.png)

## Más capturas

| Consola en vivo | Copias de seguridad |
|---|---|
| ![Consola del servidor](docs/capturas/consola.png) | ![Copias de seguridad](docs/capturas/copias.png) |

### ¿Prefieres la terminal?

En Linux y macOS puedes manejarlo todo sin ventana, con las flechas y Enter: `./start.sh --cli` o `./start.command --cli`.

![Menú de la terminal](docs/capturas/terminal.png)

## ¿Algo falló?

Pulsa **Reportar un problema**, abajo a la izquierda. La app prepara un texto con lo necesario para entender el fallo, sin tu usuario, direcciones IP, nombres de jugadores ni chat. **No envía nada sola:** tú lo revisas y lo mandas por GitHub o lo copias.

## ¿Tus amigos no pueden entrar?

| Revisa | Qué hacer |
|---|---|
| **La red** | Todos deben estar en el mismo WiFi o router. Las redes de invitados suelen aislar los equipos. |
| **La versión** | La del juego debe ser la misma que la del servidor. |
| **El firewall** | Si la app avisa de que bloquea la entrada, pulsa **Dejar entrar a mis amigos**. Abre solo lo que usa el servidor y solo para tu red local. |
| **La VPN** | Apágala en el equipo del servidor y en el de tu amigo. |
| **La cuenta** | Si sale "Failed to verify username" o "sesión no válida", activa **Permitir no premium** en Ajustes. |

¿Sigue sin funcionar? [Abre un issue](https://github.com/galleto/CraftEnCasa/issues) y cuenta qué sistema usas y qué mensaje aparece.

## Seguridad

- **Solo en tu red.** La app no abre puertos del router ni publica el servidor en internet.
- **Descargas oficiales.** El servidor, Java y los plugins de Bedrock vienen de sus sitios oficiales y se verifican antes de usarse. Los plugins y mods del buscador vienen de Modrinth y también se verifican.
- **Modo no premium.** Viene activado: cualquiera en tu red puede entrar con cualquier nombre, incluso el de un admin. Úsalo solo en casa.
- **Cambiar entre premium y no premium** cambia la identidad de los jugadores, que pueden perder su inventario en ese mundo. La app avisa y hace una copia antes.
- **Sin launchers.** No incluye ni descarga el juego.

## Tus archivos

Servidores, mundos, copias y Java se guardan en la carpeta `CraftEnCasa` de tu usuario, o en `MinecraftLANMode` si ya usabas la app con su nombre anterior. Para desinstalar, borra la app. Borra también esa carpeta **solo si ya no quieres tus mundos**. Si diste permiso en el firewall, esa regla se quita aparte.

## Para desarrolladores

Hecha en [Go](https://go.dev) con [Fyne](https://fyne.io) para la ventana y [Bubble Tea](https://github.com/charmbracelet/bubbletea) para la terminal; las dos usan la misma lógica. Con Go, un compilador de C y las [librerías que pide Fyne](https://docs.fyne.io/started/), `./start.sh` o `./start.command` compilan y abren la app.

## Licencia

Código con licencia [MIT](LICENSE), por **Galleto** ([GitHub](https://github.com/galleto) · [Instagram](https://www.instagram.com/nosoygael01/)). La fuente Nunito usa la [SIL OFL](internal/gui/fuentes/OFL.txt) y las licencias de las librerías van en cada Release.

<sub>Proyecto de aficionados. No es un producto oficial de Minecraft ni está aprobado por Mojang o Microsoft, ni relacionado con ellos.</sub>
