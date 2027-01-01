<div align="center">

![CraftEnCasa](docs/en/capturas/portada.png)

[Español](README.md) · **English**

### Want a server at home to play Minecraft with your friends? Here is the solution.

Open the app, press **Create and start** and that's it: your friends join from the same network or, in testing, from their own home.<br>
No files to configure, no Java to install and no hosting to pay for.

<sub>It used to be called Minecraft LAN Mode. If you already used it, your servers are still there.</sub>

[![Download](https://img.shields.io/github/v/release/galleto/CraftEnCasa?label=download&color=3b7d26&style=for-the-badge)](https://github.com/galleto/CraftEnCasa/releases/latest)
[![Tests](https://img.shields.io/github/actions/workflow/status/galleto/CraftEnCasa/compilar.yml?branch=main&label=tests&style=for-the-badge)](https://github.com/galleto/CraftEnCasa/actions/workflows/compilar.yml)
[![MIT License](https://img.shields.io/github/license/galleto/CraftEnCasa?label=license&color=c98343&style=for-the-badge)](LICENSE)

[Download](#download) · [Start](#start-playing) · [Remote](#playing-remotely-in-testing) · [Phone](#playing-from-a-phone-bedrock) · [Help](#your-friends-cant-join) · [Security](#security) · [Discord](https://discord.gg/qqa7ncseqw)

</div>

> **The app opens in Spanish.** To switch to English, press **English** at the bottom left of the window, or choose it in the terminal menu. It remembers your choice.

![Overview of a running server with two players](docs/en/capturas/panel.png)

## Why use it

| | |
|---|---|
| **Ready in minutes** | It downloads the official server and the Java each version needs. |
| **For premium and non-premium** | Allow accounts without a purchased game, or not, with a switch. |
| **Joining is easy** | The app gives you the address: copy it, send it to your friends and done. |
| **Remote play too** *(in testing)* | Your friends join from their home without installing anything: they just open their Minecraft. |
| **You decide who joins** | If someone wants to join, the app tells you their name and you choose: let them in or block them. |
| **From a phone too** | Make a Bedrock-only server, or bring Java players together in the same world with phones, tablets and Minecraft for Windows. |
| **Normal, with plugins or with mods** | Vanilla, Paper, Purpur, Fabric, NeoForge, Forge, Quilt and Arclight. You can change the type whenever you want. |
| **Bring your world** | Import your single-player game with your inventory and position. |
| **Your world, safe** | Backups without stopping the game, and also before every delicate change. |
| **Everything at hand** | Live console, players, admins, whitelist and settings in a single window. |
| **In Spanish and English** | Switch languages whenever you want, at the bottom left of the window. |

## Download

| System | Download |
|---|---|
| **Windows** 10 or 11, 64-bit | [CraftEnCasa-Windows.exe](https://github.com/galleto/CraftEnCasa/releases/latest/download/CraftEnCasa-Windows.exe) |
| **Linux** 64-bit, Intel or AMD | [CraftEnCasa-Linux.tar.gz](https://github.com/galleto/CraftEnCasa/releases/latest/download/CraftEnCasa-Linux.tar.gz) |
| **macOS** 12 or later, Apple Silicon and Intel | [CraftEnCasa-macOS.tar.gz](https://github.com/galleto/CraftEnCasa/releases/latest/download/CraftEnCasa-macOS.tar.gz) |

Only the person hosting the server installs it. Your friends only need Minecraft.

### Opening it for the first time

The app has no paid signature, so Windows and macOS show a warning. Expand your system to see the steps.

<details>
<summary><b>Windows</b></summary>

1. Double-click `CraftEnCasa-Windows.exe`.
2. If **"Windows protected your PC"** shows up, press **More info** and then **Run anyway**.

If that option doesn't appear, your computer may have **Smart App Control** turned on, which blocks unsigned programs. I don't recommend turning it off just for this app: use another computer as the server.

**If your antivirus flags it as a threat**, don't turn it off or give the app permission. Check that you downloaded it from [Releases](https://github.com/galleto/CraftEnCasa/releases/latest), that it is the latest version, and [open an issue](https://github.com/galleto/CraftEnCasa/issues) with the name of the threat. It sometimes happens with new, unsigned programs, but I'd rather check it.

</details>

<details>
<summary><b>macOS</b></summary>

1. Double-click the `.tar.gz` to unpack it.
2. Open the folder and double-click `CraftEnCasa`. macOS will block it: close the warning.
3. Go to **System Settings > Privacy & Security**, scroll down to **Security** and press the button to open it anyway.
4. Confirm and type your password.

If you prefer the Terminal, this command removes the warning for that folder only (change the path if you saved it somewhere else):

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

You can close the terminal: the window stays open. To open it without a terminal next time, `./start.sh --menu` adds it to the applications menu.

The window needs a distribution from 2022 or later. If it doesn't open, use `./start.sh --cli`.

</details>

## Start playing

When you press **New server**, you first choose where your friends are:

| | Type | To play with… |
|:---:|---|---|
| <img src="docs/iconos/local.png" height="40" alt="Cookie"> | **Local server** | people on your same WiFi or router |
| <img src="docs/iconos/distancia.png" height="40" alt="Cookie next to a server"> | **Remote server** *(in testing)* | friends who are at their home |

That same icon shows up later in your server list, to tell them apart.

![Choosing between a local or remote server](docs/en/capturas/elegir.png)

### In the same house

![Creating a server](docs/en/capturas/crear.png)

1. **Set it up.** Choose **Local server** and then whether you play **Java** or **Bedrock**. Everything else is already chosen; change only what you want.
2. **Create it.** Read and accept the Minecraft EULA, and press **Create and start**.
3. **Tell your friends.** Press **Copy** and send them the address. On Java, with the same game version, they go to **Multiplayer > Direct Connection** and paste it. The first time each person joins, including you, their name shows up in **Players** for you to accept.
4. **Join too**, from the same computer, with the address shown in the overview.

When you close the app, the world is saved and the server stops.

### You decide who joins

New servers come with the whitelist on. The first time someone tries to join, Minecraft rejects them and you get a notice with their name. In **Players** you choose **Let in** or **Block**; if you accept them, they just try again.

![Notice of someone who wants to join](docs/en/capturas/jugadores.png)

## Playing remotely (in testing)

Your friends join from their home and **install nothing**: only you use the app.

1. Create a **Remote server**, for Java, Bedrock or both together, and start it.
2. In the overview, press **Let them in**. Your system may ask for permission.
3. Press **Copy invitation** and send it to your friend: it includes the address and the steps. It is the same for everyone.
4. When they try to join, accept them in **Players**.

![Overview of a remote server](docs/en/capturas/distancia.png)

**Before inviting anyone, keep in mind:**

- **Everyone needs IPv6**, you and your friends. **Test my connection** checks yours, and they can check theirs at [test-ipv6.com](https://test-ipv6.com). If someone doesn't have it, it isn't possible for now.
- **Your PC has to be on.** The server lives there; there is nothing to rent.
- **That address is your home's.** Only send it to people you trust and don't post it.
- **It is still in testing.** If it doesn't work, [tell me](https://github.com/galleto/CraftEnCasa/issues) which message shows up, without including your address.

## Playing from a phone (Bedrock)

1. **New server:** choose according to who is going to play.
   - **Bedrock only:** choose **Bedrock**. It uses [Mojang's official server](https://www.minecraft.net/download/server/bedrock), which updates by itself on start. It works on Windows and Linux; Mojang doesn't make it for Mac. It is in **beta**: it has been played from PC and phone, and consoles still need testing.
   - **Java and Bedrock together:** also turn on the question about letting the others join. This works on Mac too.
2. **A Java server you already have:** stop it and press **Let them in** in the overview. If it is Vanilla, the app switches it to Paper and keeps the world. It needs Minecraft 1.20.5 or newer.
3. On the phone, tablet or Minecraft for Windows: **Play > Servers > Add Server**. Type the address and port shown in the overview.
4. On a **Bedrock-only** server they won't be let in the first time: their name shows up in **Players** for you to accept. You can also type it beforehand, exactly as in their Xbox profile.

**With mods:** they can't be installed on Bedrock. Bedrock players can only join if the mods are server-side only, with Fabric or NeoForge.

They join with their Microsoft account, without buying Java. To bring them together with Java players, the app installs [Geyser and Floodgate](https://geysermc.org), two free plugins, and keeps them up to date; there, their name starts with a dot.

A Bedrock-only world can't be moved to Java later, or the other way around, and Bedrock worlds can't be imported yet. Bedrock players can't use mods that have to be installed in the game. **Xbox, PlayStation and Switch** don't let you type an address: they need [another app that shows them the server](https://geysermc.org/wiki/geyser/using-geyser-with-consoles/).

## Choose how you want to play

| | I want… | Server type | My friends |
|:---:|---|---|---|
| <img src="docs/iconos/normal.png" height="40" alt="Chocolate chip cookie"> | **Normal Minecraft** | Vanilla, from 1.7.10, and recent snapshots | Join with their Minecraft as it is |
| <img src="docs/iconos/plugins.png" height="40" alt="Frosted cookie"> | **Plugins** | Paper (recommended) or Purpur | Join with their Minecraft as it is |
| <img src="docs/iconos/mods.png" height="40" alt="Chocolate cookie with gems"> | **Mods** | Fabric (recommended), NeoForge, Forge or Quilt | Usually need the same mods |
| <img src="docs/iconos/both.png" height="40" alt="Half and half cookie"> | **Plugins and mods** | Arclight, for people who know their way around | Usually need the same mods |
| <img src="docs/iconos/pack.png" height="40" alt="Tower of cookies"> | **A modpack** | Whichever the modpack asks for | Install the same modpack |

Only what you choose gets downloaded. Each type has its own versions: the app shows you the available ones.

Spigot isn't listed because it doesn't publish a ready-to-download server, but Paper and Purpur use its plugins. Glowstone isn't either: it hasn't released a version since 2021.

> Versions before 1.18.1 are no longer maintained. The app uses the ones that include the Log4j security fix; even so, only play with people you trust.

## Cookie-saver: save when nobody is playing

A server that is on all day takes up memory even when it is empty. With **Cookie-saver** it goes to sleep by itself and wakes up when someone wants to join. In **Settings > Saving energy**, choose how many minutes it waits with nobody playing. It is off by default.

- **On Java**, whoever tries to join is told they woke it up, and joins again in a minute. With many mods it takes longer.
- **On Bedrock** it wakes up in a few seconds and they usually get in on the first try. If not, try again.
- **Looking at the server list doesn't wake it up**, and from the internet, on Java, only someone on your list can.
- **Keep the app open and the PC on.** Asleep it frees memory, but the power your PC uses doesn't change much. If the PC goes to sleep, nobody can join until you turn it back on.

While someone is playing, or while the remote way in is open, the app keeps the PC from going to sleep by itself.

**If the server crashes, the app starts it again** and tells you in the Panel. If it crashes more than three times in an hour, it stays off and tells you why.

## Updating the app

When a new version comes out, the app tells you on the left with **Update the app**. There you see what changed and, if you want, it downloads, replaces itself and opens again. Your servers and worlds are not touched, and it never updates unless you ask.

- **Stop your servers first**, so nobody loses their game.
- **If something fails, you keep the version you had.** The new one is only used if it arrived complete and opens on your computer.
- **If you have v1.3.0-beta3 or older**, download the new one yourself this time: those don't have the button yet.

## Plugins, mods and modpacks

![Plugins of a server](docs/en/capturas/plugins.png)

- **If you only know the name:** in **With mods**, press **Search by name**. It finds mods and modpacks, and the app sets the server type and version they need.
- **When creating the server:** press **Choose plugins** or **Choose mods**, check the ones you want and they are installed on start, along with what they need.
- **Later:** with the server stopped, open the **Plugins** or **Mods** tab to add, turn off, update or remove.
- **With your own `.jar`:** upload it in that tab or drag it onto the window. If you are creating the server, use **Create without starting**.

**Do your friends need the same mods?** The **Mods** tab tells you which ones and puts them together in a file to share: a `.mrpack`, which Prism Launcher and Modrinth App install by themselves, and a `.zip` with the steps for any other launcher. If someone is missing a required mod, Minecraft won't let them in.

![Server mods and what friends need](docs/en/capturas/mods.png)

**Mods and phones at the same time?** It is possible with Fabric or NeoForge, on the Minecraft version Geyser requires. Java mods can't be installed on Bedrock, so there the app only offers the ones that work on the server.

The catalog is [Modrinth](https://modrinth.com) and it only shows what is available for your server. Plugins and mods are made by other people: only install the ones you know or trust. A mod that is only on CurseForge has to be downloaded separately and uploaded as a `.jar`.

**Is your modpack only on CurseForge?** That is the case for DeceasedCraft or Cursed Walking, and for some that are incomplete on Modrinth, like Better MC. CurseForge does not let this app download them by itself, but a single file is enough:

1. On CurseForge, open the modpack, go to **Files**, choose the version and download the **Server Pack** from *Additional Files*.
2. In the app: **New server > Modpack > From CurseForge [Beta] > Use a file**, and choose the `.zip` without unzipping it.

The app recognises the Minecraft version and the Forge, NeoForge or Fabric one, copies the mods and keeps the modpack's world type. It also accepts `.mrpack` files. Your friends install the normal modpack from their launcher, in the same version.

## How your server will look

Before creating it, or later in **Settings**, you can give it a message with colors and an icon, with a preview of the Multiplayer list.

![Preview of the server in Multiplayer](docs/en/capturas/aspecto.png)

## More screenshots

| Live console | Backups |
|---|---|
| ![Server console](docs/en/capturas/consola.png) | ![Backups](docs/en/capturas/copias.png) |

### Prefer the terminal?

On Linux and macOS you can manage everything without a window, with the arrow keys and Enter: `./start.sh --cli` or `./start.command --cli`.

![Terminal menu](docs/en/capturas/terminal.png)

## Something went wrong?

Press the **bitten cookie**, at the bottom left. The app prepares a text with what is needed to understand the problem, without your username, IP addresses, player names or chat. **It doesn't send anything by itself:** you review it and send it through GitHub, or copy it. You can write to me in English or Spanish.

## Your friends can't join?

| Check | What to do |
|---|---|
| **The network** | On a local server, everyone must be on the same WiFi or router. Guest networks usually isolate devices. |
| **Remote** | You must have let them in from the overview, and your friend needs IPv6: have them check at [test-ipv6.com](https://test-ipv6.com). |
| **Your list** | If they are told they are not on the list or not invited, accept or add them in **Players**. |
| **The version** | The game version must be the same as the server's. |
| **The firewall** | If the app warns that it blocks your friends, press **Let my friends in**. It only opens what the server uses and only for your local network. |
| **The VPN** | Turn it off on the server's computer and on your friend's. |
| **The account** | If "Failed to verify username" or "Invalid session" shows up, turn on **Allow non-premium** in Settings. |

Still not working? Ask on [Discord](https://discord.gg/qqa7ncseqw) or [open an issue](https://github.com/galleto/CraftEnCasa/issues), and say which system you use and which message appears.

## Security

- **Only on your network.** A local server is not published on the internet.
- **Remote (in testing).** For Java, for Bedrock or for both in the same world, and everyone needs IPv6. The way in opens when you ask for it and closes when you stop the server, when you close the app or after 12 hours, if nobody is playing. It warns you before closing, and you can give it 12 more hours or keep it open until you stop the server (40 days at most). From the internet people only reach the app, which lets the right people through: on premium Java and on Bedrock each player joins with their account and has to be on your list; on non-premium Java, where anyone can type someone else's name, the app remembers which internet connection you accepted each friend from and tells you again if that name arrives from another one, and admins can only join from home. The address is written with [sslip.io](https://sslip.io), which only translates it: the game goes direct.
- **You decide who joins.** New servers come with the whitelist on. If someone who isn't on your list tries, the app tells you and you choose between letting them in or blocking them. On Windows, people have to type the address of a Bedrock-only server for the notice to show up.
- **Test my connection.** Only if you use it, it opens a test page for up to 10 minutes, with no access to your server or your files, to find out if someone from outside could join. Then it closes the way in. It doesn't use third-party services.
- **Official downloads.** The server, Java and the Bedrock plugins come from their official sites and are verified before use. The plugins and mods in the search come from Modrinth and are verified too.
- **Looking for new versions.** When it opens and every 12 hours, the app asks GitHub if there is a new version. It sends nothing about you or your servers.
- **Non-premium mode.** It is on by default: on your network, anyone can use the name of someone on your list, even an admin's. Only use it with people you trust.
- **Switching between premium and non-premium** changes the players' identity, and they may lose their inventory in that world. The app warns you and makes a backup first.
- **No launchers.** It doesn't include or download the game.

## Your files

Servers, worlds, backups and Java are kept in the `CraftEnCasa` folder of your user, or in `MinecraftLANMode` if you already used the app under its previous name. To uninstall, delete the app. Delete that folder too **only if you no longer want your worlds**. If you gave permission in the firewall, that rule is removed separately.

## For developers

Made in [Go](https://go.dev) with [Fyne](https://fyne.io) for the window and [Bubble Tea](https://github.com/charmbracelet/bubbletea) for the terminal; both use the same logic. With Go, a C compiler and the [libraries Fyne needs](https://docs.fyne.io/started/), `./start.sh` or `./start.command` build and open the app. Texts are written in Spanish in the code, and their English version is in `internal/idioma/ingles.go`.

## License

Code under the [MIT](LICENSE) license, by **Galleto** ([GitHub](https://github.com/galleto) · [Instagram](https://www.instagram.com/nosoygael01/)). The Nunito font uses the [SIL OFL](internal/gui/fuentes/OFL.txt) and the library licenses are included in each Release.

<sub>A fan project. It is not an official Minecraft product, and it is not approved by or associated with Mojang or Microsoft.</sub>
