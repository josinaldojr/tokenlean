<#
.SYNOPSIS
  Instala (ou remove) o tokenlean: compila o tl.exe, copia para o PATH, copia a skill e registra os hooks.

.DESCRIPTION
  Idempotente: pode ser rodado de novo depois de qualquer mudança no código.
  - testa e compila o tl.exe (go test + go build)
  - copia para -BinDir (padrão ~\.local\bin, que deve estar no PATH)
  - copia skill\tokenlean para <ClaudeDir>\skills\tokenlean
  - mescla os hooks PreToolUse (Bash e Read -> "tl hook") em <ClaudeDir>\settings.json,
    sem tocar em nada além disso; faz backup antes de qualquer alteração.

.PARAMETER Uninstall   Remove tl.exe, a skill e as entradas "tl hook" do settings.json (dados em ~\.tokenlean ficam).
.PARAMETER SkipTests   Não roda go test antes de compilar.
.PARAMETER NoHooks     Não mexe no settings.json.
.PARAMETER ClaudeDir   Pasta de configuração do Claude Code (padrão ~\.claude).
.PARAMETER BinDir      Pasta de destino do tl.exe (padrão ~\.local\bin).
#>
[CmdletBinding()]
param(
    [switch]$Uninstall,
    [switch]$SkipTests,
    [switch]$NoHooks,
    [string]$ClaudeDir = (Join-Path $HOME '.claude'),
    [string]$BinDir = (Join-Path $HOME '.local\bin')
)

$ErrorActionPreference = 'Stop'
$Root = $PSScriptRoot
$Settings = Join-Path $ClaudeDir 'settings.json'
$SkillDst = Join-Path $ClaudeDir 'skills\tokenlean'
$ExeDst = Join-Path $BinDir 'tl.exe'
$HookCmd = 'tl hook'
$Matchers = @('Bash', 'Read')

function Write-Step($msg) { Write-Host "==> $msg" -ForegroundColor Cyan }

function Read-Settings {
    if (-not (Test-Path $Settings)) { return [pscustomobject]@{} }
    $raw = Get-Content $Settings -Raw
    if ([string]::IsNullOrWhiteSpace($raw)) { return [pscustomobject]@{} }
    return $raw | ConvertFrom-Json
}

function Save-Settings($obj) {
    $json = $obj | ConvertTo-Json -Depth 20
    # UTF-8 sem BOM, em qualquer versão do PowerShell
    [IO.File]::WriteAllText($Settings, $json + "`n", (New-Object Text.UTF8Encoding($false)))
}

function Backup-Settings {
    if (Test-Path $Settings) {
        $bak = "$Settings.bak-tokenlean"
        if (-not (Test-Path $bak)) { Copy-Item $Settings $bak; Write-Host "    backup: $bak" }
    }
}

function Test-IsTlEntry($entry) {
    foreach ($h in @($entry.hooks)) { if ($h.command -eq $HookCmd) { return $true } }
    return $false
}

# ---------------------------------------------------------------- uninstall
if ($Uninstall) {
    Write-Step 'Removendo hooks do settings.json'
    if (Test-Path $Settings) {
        $j = Read-Settings
        if ($j.PSObject.Properties.Name -contains 'hooks' -and $j.hooks.PSObject.Properties.Name -contains 'PreToolUse') {
            Backup-Settings
            $keep = @(@($j.hooks.PreToolUse) | Where-Object { -not (Test-IsTlEntry $_) })
            if ($keep.Count -gt 0) { $j.hooks.PreToolUse = $keep } else { $j.hooks.PSObject.Properties.Remove('PreToolUse') }
            if (@($j.hooks.PSObject.Properties).Count -eq 0) { $j.PSObject.Properties.Remove('hooks') }
            Save-Settings $j
            Write-Host '    entradas "tl hook" removidas'
        } else { Write-Host '    nada a remover' }
    }
    Write-Step 'Removendo skill e binário'
    if (Test-Path $SkillDst) { Remove-Item $SkillDst -Recurse -Force; Write-Host "    $SkillDst" }
    if (Test-Path $ExeDst) {
        try { Remove-Item $ExeDst -Force } catch { Move-Item $ExeDst "$ExeDst.old" -Force }
        Write-Host "    $ExeDst"
    }
    Write-Host 'Desinstalado. Métricas em ~\.tokenlean foram mantidas.' -ForegroundColor Green
    return
}

# ---------------------------------------------------------------- build
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw 'Go não encontrado no PATH.' }
Push-Location $Root
try {
    if (-not $SkipTests) {
        Write-Step 'go test ./...'
        & go test ./...
        if ($LASTEXITCODE -ne 0) { throw 'Testes falharam; instalação abortada (use -SkipTests para ignorar).' }
    }
    Write-Step 'go build'
    & go build -o tl.exe ./cmd/tl
    if ($LASTEXITCODE -ne 0) { throw 'Falha na compilação.' }
} finally { Pop-Location }

# ---------------------------------------------------------------- binary
Write-Step "Copiando tl.exe para $BinDir"
New-Item -ItemType Directory -Force $BinDir | Out-Null
if (Test-Path $ExeDst) {
    # um .exe em uso não pode ser sobrescrito, mas pode ser renomeado
    $old = "$ExeDst.old"
    if (Test-Path $old) { Remove-Item $old -Force -ErrorAction SilentlyContinue }
    Move-Item $ExeDst $old -Force
}
Copy-Item (Join-Path $Root 'tl.exe') $ExeDst -Force
Remove-Item "$ExeDst.old" -Force -ErrorAction SilentlyContinue
$onPath = ($env:PATH -split ';') | Where-Object { $_.TrimEnd('\') -ieq $BinDir.TrimEnd('\') }
if (-not $onPath) { Write-Warning "$BinDir não está no PATH desta sessão; adicione-o ao PATH do usuário." }

# ---------------------------------------------------------------- skill
Write-Step "Copiando skill para $SkillDst"
New-Item -ItemType Directory -Force (Split-Path $SkillDst) | Out-Null
if (Test-Path $SkillDst) { Remove-Item $SkillDst -Recurse -Force }
Copy-Item (Join-Path $Root 'skill\tokenlean') $SkillDst -Recurse

# registro da instalação: `tl doctor` usa para detectar binário/skill desatualizados
if (-not $PSBoundParameters.ContainsKey('BinDir') -and -not $PSBoundParameters.ContainsKey('ClaudeDir')) {
    $rec = Join-Path $HOME '.tokenlean'
    New-Item -ItemType Directory -Force $rec | Out-Null
    @{ repo = $Root; exe = $ExeDst; skill = $SkillDst; installedAt = (Get-Date).ToString('o') } |
        ConvertTo-Json | Set-Content (Join-Path $rec 'install.json') -Encoding utf8
}

# ---------------------------------------------------------------- hooks
if ($NoHooks) {
    Write-Host 'Hooks ignorados (-NoHooks).'
} else {
    Write-Step "Registrando hooks em $Settings"
    New-Item -ItemType Directory -Force $ClaudeDir | Out-Null
    $j = Read-Settings
    if (-not ($j.PSObject.Properties.Name -contains 'hooks')) {
        $j | Add-Member -NotePropertyName hooks -NotePropertyValue ([pscustomobject]@{})
    }
    $pre = @()
    if ($j.hooks.PSObject.Properties.Name -contains 'PreToolUse') { $pre = @($j.hooks.PreToolUse) }

    $added = @()
    foreach ($m in $Matchers) {
        $has = $pre | Where-Object { $_.matcher -eq $m -and (Test-IsTlEntry $_) }
        if (-not $has) {
            $pre += [pscustomobject]@{ matcher = $m; hooks = @([pscustomobject]@{ type = 'command'; command = $HookCmd }) }
            $added += $m
        }
    }
    if ($added.Count -gt 0) {
        Backup-Settings
        if ($j.hooks.PSObject.Properties.Name -contains 'PreToolUse') { $j.hooks.PreToolUse = $pre }
        else { $j.hooks | Add-Member -NotePropertyName PreToolUse -NotePropertyValue $pre }
        Save-Settings $j
        Write-Host "    adicionados: $($added -join ', ')"
    } else {
        Write-Host '    já configurado; settings.json não foi alterado'
    }
}

Write-Host ''
Write-Host 'Pronto. Abra uma sessão nova do Claude Code para os hooks e a skill valerem.' -ForegroundColor Green
