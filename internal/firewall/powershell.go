package firewall

import (
	"encoding/base64"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Guiones de PowerShell. Se usan sus objetos y no el texto de netsh, que cambia con el
// idioma de Windows.

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// longPath cambia rutas cortas, como C:\Users\RUNNER~1, por las completas: el firewall
// de Windows rechaza las cortas. Si no se puede, devuelve la misma.
func longPath(p string) string {
	if full, err := filepath.EvalSymlinks(p); err == nil {
		return full
	}
	return p
}

func encodePS(script string) string {
	var b []byte
	for _, u := range utf16.Encode([]rune(script)) {
		b = append(b, byte(u), byte(u>>8))
	}
	return base64.StdEncoding.EncodeToString(b)
}

// checkScript escribe open, blocked o missing. Una regla que bloquea gana siempre.
func checkScript(t Target) string {
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$java = %s; $port = %d
$fw = New-Object -ComObject HNetCfg.FwPolicy2
$now = $fw.CurrentProfileTypes
$on = $false; $all = $false; $free = $true
foreach ($p in 1, 2, 4) {
  if (($now -band $p) -and $fw.FirewallEnabled($p)) {
    $on = $true
    if ($fw.BlockAllInboundTraffic($p)) { $all = $true }
    if ($fw.DefaultInboundAction($p) -ne 1) { $free = $false }
  }
}
if (-not $on) { 'open'; exit }
if ($all) { 'blocked'; exit }
$allow = $false
foreach ($r in $fw.Rules) {
  if ($r.Direction -ne 1 -or -not $r.Enabled -or -not ($r.Profiles -band $now)) { continue }
  if ($r.Protocol -ne 6 -and $r.Protocol -ne 256) { continue }
  if ($r.serviceName -or $r.LocalAppPackageId) { continue }
  if ($r.ApplicationName -and [Environment]::ExpandEnvironmentVariables($r.ApplicationName) -ne $java) { continue }
  $ports = $r.LocalPorts
  if ($ports -and $ports -ne '*') {
    $hit = $false
    foreach ($x in $ports.Split(',')) {
      $a, $b = $x.Trim().Split('-')
      if (-not $b) { $b = $a }
      if ($a -match '^\d+$' -and $b -match '^\d+$' -and [int]$a -le $port -and $port -le [int]$b) { $hit = $true }
    }
    if (-not $hit) { continue }
  }
  if ($r.Action -eq 0) { 'blocked'; exit }
  if (-not $r.RemoteAddresses -or $r.RemoteAddresses -eq '*' -or $r.RemoteAddresses -match 'LocalSubnet') { $allow = $true }
}
if ($allow -or $free) { 'open' } else { 'missing' }
`, psQuote(longPath(t.Java)), t.Port)
}

// allowScript necesita permiso de administrador. Quita los bloqueos que deja Windows
// si alguien pulso "Cancelar" en su aviso, y solo permite la red local.
func allowScript(t Target) string {
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$java = %s; $port = %d; $name = "minecraft-lan-mode-$port"
Get-NetFirewallApplicationFilter -Program $java -ErrorAction SilentlyContinue | Get-NetFirewallRule |
  Where-Object { $_.Direction -eq 'Inbound' -and $_.Action -eq 'Block' } | Remove-NetFirewallRule
Remove-NetFirewallRule -Name $name -ErrorAction SilentlyContinue
New-NetFirewallRule -Name $name -DisplayName "Minecraft LAN Mode (puerto $port)" -Direction Inbound -Action Allow -Protocol TCP -LocalPort $port -RemoteAddress LocalSubnet -Program $java -Profile Any | Out-Null
`, psQuote(longPath(t.Java)), t.Port)
}

// elevateScript abre el aviso de Windows que pide permiso y espera el resultado.
func elevateScript(t Target) string {
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
try {
  $p = Start-Process powershell.exe -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList '-NoProfile', '-NonInteractive', '-EncodedCommand', '%s'
} catch { exit 126 }
exit $p.ExitCode
`, encodePS(allowScript(t)))
}

func powershell(script string) []string {
	return []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-OutputFormat", "Text", "-EncodedCommand", encodePS("$ProgressPreference = 'SilentlyContinue'\n" + script)}
}
