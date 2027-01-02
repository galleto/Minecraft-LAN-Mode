<div align="center">

![CraftEnCasa](docs/capturas/portada.png)

**Español** · [English](README.en.md)

### ¿Quieres montar un servidor en casa para jugar con tus amigos? Aquí está la solución.

Abre la app, pulsa **Crear e iniciar** y listo: tus amigos entran desde la misma red o, en pruebas, desde su casa.<br>
Sin configurar archivos, sin instalar Java y sin pagar un hosting.

<sub>Antes se llamaba Minecraft LAN Mode. Si ya la usabas, tus servidores siguen ahí.</sub>

[![Descargar](https://img.shields.io/github/v/release/galleto/CraftEnCasa?label=descargar&color=3b7d26&style=for-the-badge)](https://github.com/galleto/CraftEnCasa/releases/latest)
[![Compilación](https://img.shields.io/github/actions/workflow/status/galleto/CraftEnCasa/compilar.yml?branch=main&label=pruebas&style=for-the-badge)](https://github.com/galleto/CraftEnCasa/actions/workflows/compilar.yml)
[![Licencia MIT](https://img.shields.io/github/license/galleto/CraftEnCasa?label=licencia&color=c98343&style=for-the-badge)](LICENSE)

[Descargar](#descargar) · [Empezar](#empieza-a-jugar) · [A distancia](#jugar-a-distancia-en-pruebas) · [Celular](#jugar-desde-el-celular-bedrock) · [Ayuda](#tus-amigos-no-pueden-entrar) · [Seguridad](#seguridad) · [Discord](https://discord.gg/qqa7ncseqw)

</div>

![Panel de un servidor encendido con dos jugadores](docs/capturas/panel.png)

## Por qué usarla

| | |
|---|---|
| **Lista en minutos** | Descarga el servidor oficial y el Java que necesita cada versión. |
| **Para premium y no premium** | Permite o no las cuentas no premium con un interruptor. |
| **Entrar es fácil** | La app te da la dirección: la copias, se la pasas a tus amigos y listo. |
| **También a distancia** *(en pruebas)* | Tus amigos entran desde su casa sin instalar nada: solo abren su Minecraft. |
| **Tú decides quién entra** | Si alguien quiere entrar, la app te avisa con su nombre y eliges: dejarlo entrar o bloquearlo. |
| **También desde el celular** | Haz un servidor solo de Bedrock, o junta en el mismo mundo a los de Java con celulares, tablets y Minecraft para Windows. |
| **Normal, con plugins o con mods** | Vanilla, Paper, Purpur, Fabric, NeoForge, Forge, Quilt y Arclight. Puedes cambiar de tipo cuando quieras. |
| **Trae tu mundo** | Importa tu partida de un jugador con tu inventario y tu posición. |
| **Tu mundo, a salvo** | Copias de seguridad sin parar el juego, y también antes de cada cambio delicado. |
| **Todo a mano** | Consola en vivo, jugadores, admins, whitelist y ajustes en una sola ventana. |
| **En español e inglés** | Abre en español, y con **English**, abajo a la izquierda, cambias de idioma. |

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

Al pulsar **Nuevo servidor**, primero eliges dónde están tus amigos:

| | Tipo | Para jugar con… |
|:---:|---|---|
| <img src="docs/iconos/local.png" height="40" alt="Galleta"> | **Servidor local** | quienes están en tu mismo WiFi o router |
| <img src="docs/iconos/distancia.png" height="40" alt="Galleta junto a un servidor"> | **Servidor a distancia** *(en pruebas)* | amigos que están en su casa |

Ese mismo icono sale después en tu lista de servidores, para distinguirlos.

![Elegir entre servidor local o a distancia](docs/capturas/elegir.png)

### En la misma casa

![Crear un servidor](docs/capturas/crear.png)

1. **Prepáralo.** Elige **Servidor local** y después si juegas en **Java** o **Bedrock**. Lo demás ya viene elegido; cambia solo lo que quieras.
2. **Créalo.** Lee y acepta la EULA de Minecraft, y pulsa **Crear e iniciar**.
3. **Avisa a tus amigos.** Pulsa **Copiar** y pásales la dirección. En Java, con la misma versión del juego, entran en **Multijugador > Conexión directa** y la pegan. La primera vez que entre cada uno, y también tú, saldrá en **Jugadores** para que lo aceptes.
4. **Entra tú también**, desde el mismo equipo, con la dirección que sale en el panel.

Al cerrar la app, el mundo se guarda y el servidor se apaga.

### Tú decides quién entra

Los servidores nuevos traen encendida la lista de permitidos. La primera vez que alguien intenta entrar, Minecraft lo rechaza y a ti te llega un aviso con su nombre. En **Jugadores** eliges **Dejar entrar** o **Bloquear**; si lo aceptas, que vuelva a intentarlo y ya está dentro.

![Aviso de alguien que quiere entrar](docs/capturas/jugadores.png)

## Jugar a distancia (en pruebas)

Tus amigos entran desde su casa y **no instalan nada**: la app solo la usas tú.

1. Crea un **Servidor a distancia**, de Java, de Bedrock o de los dos juntos, e inícialo.
2. En el panel, pulsa **Dejarlos entrar**. Tu sistema puede pedirte permiso.
3. Pulsa **Copiar invitación** y mándasela a tu amigo: lleva la dirección y los pasos. Es la misma para todos.
4. La primera vez que intente entrar, a ti te sale su nombre: acéptalo en **Jugadores** y que vuelva a entrar.

![Panel de un servidor a distancia](docs/capturas/distancia.png)

**Antes de invitar a alguien, ten en cuenta:**

- **Todos necesitan IPv6**, tú y tus amigos. Con **Probar mi conexión** revisas la tuya, y ellos la suya en [test-ipv6.com](https://test-ipv6.com). Si alguno no la tiene, por ahora no se puede.
- **Tu PC tiene que estar encendida.** El servidor vive ahí; no hay que contratar nada.
- **Esa dirección es la de tu casa.** Mándala solo a gente de confianza y no la publiques.
- **Sigue en pruebas.** Si no te funciona, [cuéntame](https://github.com/galleto/CraftEnCasa/issues) qué mensaje sale, sin poner tu dirección.

## Jugar desde el celular (Bedrock)

1. **Servidor nuevo:** elige según quién va a jugar.
   - **Solo Bedrock:** elige **Bedrock**. Usa el [servidor oficial de Mojang](https://www.minecraft.net/download/server/bedrock), que se actualiza solo al iniciar. Funciona en Windows y Linux; Mojang no lo hace para Mac. Está en **beta**: ya se jugó desde PC y celular, y falta probarlo en consolas.
   - **Java y Bedrock juntos:** activa además la pregunta de si entran los otros. Funciona también en Mac.
2. **Servidor de Java que ya tienes:** apágalo y pulsa **Dejarlos entrar** en el panel. Si es Vanilla, la app lo pasa a Paper y conserva el mundo. Necesita Minecraft 1.20.5 o más reciente.
3. En el celular, la tablet o Minecraft para Windows: **Jugar > Servidores > Agregar servidor**. Escribe la dirección y el puerto que muestra el panel.
4. En un servidor **solo de Bedrock**, la primera vez no los dejará entrar: su nombre sale en **Jugadores** para que los aceptes. También puedes escribirlo antes, igual que sale en su perfil de Xbox.

**Con mods:** en Bedrock no se pueden instalar. Los de Bedrock solo pueden entrar si los mods van únicamente en el servidor, con Fabric o NeoForge.

Entran con su cuenta de Microsoft, sin comprar Java. Para juntarlos con los de Java, la app instala [Geyser y Floodgate](https://geysermc.org), dos plugins gratuitos, y los mantiene al día; ahí su nombre lleva un punto delante.

Un mundo solo de Bedrock no se puede pasar después a Java, ni al revés, y todavía no se pueden importar mundos de Bedrock. No pueden usar mods que haya que instalar en el juego. **Xbox, PlayStation y Switch** no dejan escribir una dirección: necesitan [otra app que les muestre el servidor](https://geysermc.org/wiki/geyser/using-geyser-with-consoles/).

## Elige cómo quieres jugar

| | Quiero… | Tipo de servidor | Mis amigos |
|:---:|---|---|---|
| <img src="docs/iconos/normal.png" height="40" alt="Galleta con chispas"> | **Minecraft normal** | Vanilla, desde la 1.7.10, y snapshots recientes | Entran con su Minecraft tal cual |
| <img src="docs/iconos/plugins.png" height="40" alt="Galleta glaseada"> | **Plugins** | Paper (recomendado) o Purpur | Entran con su Minecraft tal cual |
| <img src="docs/iconos/mods.png" height="40" alt="Galleta de chocolate con gemas"> | **Mods** | Fabric (recomendado), NeoForge, Forge o Quilt | Suelen necesitar los mismos mods |
| <img src="docs/iconos/both.png" height="40" alt="Galleta mitad y mitad"> | **Plugins y mods** | Arclight, para quien ya sabe | Suelen necesitar los mismos mods |
| <img src="docs/iconos/pack.png" height="40" alt="Torre de galletas"> | **Un modpack** | El que pida el modpack | Instalan el mismo modpack |

Solo se descarga lo que elijas. Cada tipo tiene sus propias versiones: la app te enseña las que hay.

Spigot no aparece porque no publica un servidor listo para descargar, pero Paper y Purpur usan sus plugins. Glowstone tampoco: no saca versiones desde 2021.

> Las versiones anteriores a la 1.18.1 ya no tienen mantenimiento. La app usa las que llevan el arreglo de seguridad de Log4j; aun así, juega solo con gente de confianza.

## Cookie-saver: ahorra cuando nadie juega

Un servidor encendido todo el día ocupa memoria aunque esté vacío. Con **Cookie-saver** se duerme solo y despierta cuando alguien quiere entrar. En **Ajustes > Ahorro** elige cuántos minutos espera sin nadie. Viene apagado.

- **En Java**, a quien intenta entrar le sale que ya lo despertó, y vuelve a entrar en un minuto. Con muchos mods tarda más.
- **En Bedrock** despierta en unos segundos y suele entrar al primer intento. Si no, que lo intente otra vez.
- **Mirar la lista de servidores no lo despierta**, y desde internet, en Java, solo lo despierta alguien de tu lista.
- **Deja la app abierta y la PC encendida.** Dormido libera memoria, pero la luz que gasta la PC no cambia mucho. Si la PC se suspende, nadie puede entrar hasta que la enciendas.

Mientras alguien juega, o mientras la entrada a distancia esté abierta, la app evita que la PC se suspenda sola.

**Si el servidor se cae, la app lo enciende otra vez** y te avisa en el Panel. Si se cae más de tres veces en una hora, lo deja apagado y te dice por qué.

## Actualizar la app

Cuando sale una versión nueva, la app te avisa a la izquierda con **Actualizar la app**. Ahí ves qué cambió y, si quieres, se descarga, se cambia y se vuelve a abrir sola. Tus servidores y mundos no se tocan, y nunca se actualiza sin que tú lo pidas.

- **Apaga antes tus servidores**, para que nadie pierda su partida.
- **Si algo falla, sigues con la versión que tenías.** La nueva solo se usa si llegó completa y abre en tu equipo.
- **Si tienes la v1.3.0-beta3 o una anterior**, descarga la nueva a mano esta vez: esas todavía no traen el botón.

## Plugins, mods y modpacks

![Plugins de un servidor](docs/capturas/plugins.png)

- **Si solo te sabes el nombre:** en **Con mods**, pulsa **Buscar por nombre**. Encuentra mods y modpacks, y la app pone el tipo de servidor y la versión que necesitan.
- **Al crear el servidor:** pulsa **Elegir plugins** o **Elegir mods**, marca los que quieras y se instalan al iniciar, con lo que necesiten.
- **Después:** con el servidor apagado, abre la pestaña **Plugins** o **Mods** para añadir, apagar, actualizar o quitar.
- **Con tu propio `.jar`:** súbelo en esa pestaña o arrástralo a la ventana. Si estás creando el servidor, usa **Crear sin iniciar**.

**¿Tus amigos necesitan los mismos mods?** La pestaña **Mods** te dice cuáles y los junta en un archivo para pasárselo: un `.mrpack`, que Prism Launcher y Modrinth App instalan solos, y un `.zip` con los pasos para cualquier otro launcher. Si a alguien le falta un mod obligatorio, Minecraft no lo deja entrar.

![Mods del servidor y lo que necesitan los amigos](docs/capturas/mods.png)

**¿Mods y celulares a la vez?** Se puede con Fabric o NeoForge, en la versión de Minecraft que pide Geyser. En Bedrock no se pueden instalar mods de Java, así que ahí la app solo ofrece los que funcionan en el servidor.

El catálogo es [Modrinth](https://modrinth.com) y solo enseña lo que tiene versión para tu servidor. Los plugins y mods los hacen otras personas: instala solo los que conozcas o en los que confíes. Un mod que solo esté en CurseForge se baja aparte y se sube como `.jar`.

**¿Tu modpack solo está en CurseForge?** Pasa con DeceasedCraft o Cursed Walking, y con algunos que en Modrinth están incompletos, como Better MC. CurseForge no deja que esta app los baje sola, pero basta un archivo:

1. En CurseForge entra al modpack, abre **Files**, elige la versión y baja el **Server Pack** de *Additional Files*.
2. En la app: **Nuevo servidor > Modpack > Traer de CurseForge [Beta] > Usar un archivo**, y elige el `.zip` sin descomprimirlo.

La app reconoce la versión de Minecraft y de Forge, NeoForge o Fabric, copia los mods y respeta el tipo de mundo del modpack. También acepta archivos `.mrpack`. Tus amigos instalan el modpack normal desde su launcher, en la misma versión.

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

Pulsa la **galleta mordida**, abajo a la izquierda. La app prepara un texto con lo necesario para entender el fallo, sin tu usuario, direcciones IP, nombres de jugadores ni chat. **No envía nada sola:** tú lo revisas y lo mandas por GitHub o lo copias.

## ¿Tus amigos no pueden entrar?

| Revisa | Qué hacer |
|---|---|
| **La red** | En un servidor local, todos deben estar en el mismo WiFi o router. Las redes de invitados suelen aislar los equipos. |
| **A distancia** | La entrada debe estar abierta en el panel, y tu amigo necesita IPv6: que lo revise en [test-ipv6.com](https://test-ipv6.com). |
| **Tu lista** | Si le sale que no está en la lista o que no lo han invitado, acéptalo o agrégalo en **Jugadores**. |
| **La versión** | La del juego debe ser la misma que la del servidor. |
| **El firewall** | Si la app avisa de que bloquea la entrada, pulsa **Dejar entrar a mis amigos**. Abre solo lo que usa el servidor y solo para tu red local. |
| **La VPN** | Apágala en el equipo del servidor y en el de tu amigo. |
| **La cuenta** | Si sale "Failed to verify username" o "sesión no válida", activa **Permitir no premium** en Ajustes. |

¿Sigue sin funcionar? Pregunta en [Discord](https://discord.gg/qqa7ncseqw) o [abre un issue](https://github.com/galleto/CraftEnCasa/issues), y cuenta qué sistema usas y qué mensaje aparece.

## Seguridad

- **Solo en tu red.** Un servidor local no se publica en internet.
- **A distancia (en pruebas).** Para Java, para Bedrock o para los dos en el mismo mundo, y todos necesitan IPv6. La entrada se abre cuando tú lo pides y se cierra al apagar el servidor, al cerrar la app o a las 12 horas, si nadie está jugando. Antes de cerrarse te avisa, y puedes darle 12 horas más o dejarla abierta hasta que apagues el servidor (40 días como mucho). Desde internet solo se llega a la app, que deja pasar a quien corresponde: en Java premium y en Bedrock cada jugador entra con su cuenta y tiene que estar en tu lista; en Java no premium, donde cualquiera puede escribir el nombre de otro, la app recuerda desde qué internet aceptaste a cada amigo y te vuelve a avisar si ese nombre llega desde otro, y los admins solo entran desde casa. La dirección se escribe con [sslip.io](https://sslip.io), que solo la traduce: la partida va directa.
- **Tú decides quién entra.** Los servidores nuevos traen la whitelist encendida. Si alguien que no está en tu lista lo intenta, la app te avisa y eliges entre dejarlo entrar o bloquearlo. En Windows, a un servidor solo de Bedrock hay que entrar escribiendo su dirección para que salga el aviso.
- **Probar mi conexión.** Solo si la usas, abre hasta 10 minutos una página de prueba, sin acceso a tu servidor ni a tus archivos, para saber si alguien de fuera podría entrar. Después cierra la entrada. No usa servicios de terceros.
- **Descargas oficiales.** El servidor, Java y los plugins de Bedrock vienen de sus sitios oficiales y se verifican antes de usarse. Los plugins y mods del buscador vienen de Modrinth y también se verifican.
- **Buscar versiones nuevas.** Al abrirse y cada 12 horas, la app le pregunta a GitHub si hay una versión nueva. No manda nada sobre ti ni sobre tus servidores.
- **Modo no premium.** Viene activado: en tu red, cualquiera puede usar el nombre de alguien de tu lista, incluso el de un admin. Úsalo solo con gente de confianza.
- **Cambiar entre premium y no premium** cambia la identidad de los jugadores, que pueden perder su inventario en ese mundo. La app avisa y hace una copia antes.
- **Sin launchers.** No incluye ni descarga el juego.

## Tus archivos

Servidores, mundos, copias y Java se guardan en la carpeta `CraftEnCasa` de tu usuario, o en `MinecraftLANMode` si ya usabas la app con su nombre anterior. Para desinstalar, borra la app. Borra también esa carpeta **solo si ya no quieres tus mundos**. Si diste permiso en el firewall, esa regla se quita aparte.

## Para desarrolladores

Hecha en [Go](https://go.dev) con [Fyne](https://fyne.io) para la ventana y [Bubble Tea](https://github.com/charmbracelet/bubbletea) para la terminal; las dos usan la misma lógica. Con Go, un compilador de C y las [librerías que pide Fyne](https://docs.fyne.io/started/), `./start.sh` o `./start.command` compilan y abren la app.

## Agradecimientos

Gracias de corazón a:

- **Mi familia**, por jugar conmigo y animarme a compartir esto.
- **Mi grupo de Ingeniería en Sistemas del instituto**, por su apoyo constante.
- **Foxy**, por ayudarme con los modpacks.
- **Malboni**, por jugar desde Sudamérica, con Minecraft for Windows, en mi servidor de Linux.

## Licencia

Código con licencia [MIT](LICENSE), por **Galleto** ([GitHub](https://github.com/galleto) · [Instagram](https://www.instagram.com/nosoygael01/)). La fuente Nunito usa la [SIL OFL](internal/gui/fuentes/OFL.txt) y las licencias de las librerías van en cada Release.

<sub>Proyecto de aficionados. No es un producto oficial de Minecraft ni está aprobado por Mojang o Microsoft, ni relacionado con ellos.</sub>
