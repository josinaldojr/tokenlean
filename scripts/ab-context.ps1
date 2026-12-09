#requires -Version 7
<#
.SYNOPSIS
  Teste A/B do contexto fixo do Claude Code: mede quantos tokens cada componente (MCP, Chrome, skills,
  configurações do usuário, ferramentas nativas) adiciona ao 1º turno.

.DESCRIPTION
  Roda `claude -p` uma vez por variante (e repetição) com um prompt trivial, a partir de uma pasta neutra
  (sem CLAUDE.md nem .mcp.json), e lê o uso real da API no JSON de saída. Cada chamada GASTA tokens de
  verdade (poucos centavos no total; quase tudo é leitura de cache). Use -DryRun para só ver os comandos.

.PARAMETER Reps               Repetições por variante (mediana). Padrão 2.
.PARAMETER Only               Roda só as variantes citadas (ex.: -Only baseline,sem-mcp).
.PARAMETER Cwd                Pasta de execução. Padrão: pasta vazia em %TEMP%. Use a pasta do projeto para medir o peso dele.
.PARAMETER TurnsPerSession    Turnos médios por sessão, para projetar a economia (padrão 41; ajuste ao seu uso, veja `tl audit`).
.PARAMETER DryRun             Mostra os comandos sem executar nada.
.PARAMETER Yes                Não pede confirmação antes de gastar tokens.
.PARAMETER ClaudeExe          Caminho do executável (padrão: o `claude` do PATH).
#>
[CmdletBinding()]
param(
    [int]$Reps = 2,
    [string[]]$Only,
    [string]$Cwd = (Join-Path ([IO.Path]::GetTempPath()) 'tl-ab'),
    [int]$TurnsPerSession = 41,
    [switch]$DryRun,
    [switch]$Yes,
    [string]$ClaudeExe,
    [string]$Prompt = 'Responda apenas com a palavra: ok. Não use ferramentas.'
)
$ErrorActionPreference = 'Stop'

# nome -> argumentos extras. Cada variante remove UM componente (exceto as duas últimas, que combinam).
$all = [ordered]@{
    'baseline'           = @()
    'sem-mcp'            = @('--strict-mcp-config')
    'sem-chrome'         = @('--no-chrome')
    'sem-skills'         = @('--disable-slash-commands')
    'sem-config-usuario' = @('--setting-sources', 'project,local')
    'sem-ferramentas'    = @('--tools', '')
    'minimo'             = @('--strict-mcp-config', '--no-chrome', '--disable-slash-commands', '--setting-sources', 'project,local')
    'piso-sistema'       = @('--strict-mcp-config', '--no-chrome', '--disable-slash-commands', '--setting-sources', 'project,local', '--tools', '')
}
$names = if ($Only) { @($all.Keys | Where-Object { $Only -contains $_ }) } else { @($all.Keys) }
if ($names.Count -eq 0) { throw "Nenhuma variante válida em -Only. Opções: $($all.Keys -join ', ')" }
if ($names -notcontains 'baseline') { $names = @('baseline') + $names }   # delta precisa do baseline

if (-not $ClaudeExe) { $ClaudeExe = (Get-Command claude -ErrorAction Stop).Source }
New-Item -ItemType Directory -Force $Cwd | Out-Null

function Get-Argv([string[]]$extra) {
    @('-p', $Prompt, '--output-format', 'json', '--no-session-persistence') + $extra
}

function Invoke-Claude([string[]]$argv) {
    $psi = [Diagnostics.ProcessStartInfo]::new($ClaudeExe)
    foreach ($a in $argv) { $psi.ArgumentList.Add($a) }   # ArgumentList preserva "" (ex.: --tools "")
    $psi.WorkingDirectory = $Cwd
    $psi.UseShellExecute = $false
    $psi.RedirectStandardOutput = $true
    $psi.RedirectStandardError = $true
    $psi.RedirectStandardInput = $true
    $p = [Diagnostics.Process]::Start($psi)
    $p.StandardInput.Close()
    $o = $p.StandardOutput.ReadToEndAsync(); $e = $p.StandardError.ReadToEndAsync()
    if (-not $p.WaitForExit(240000)) { $p.Kill($true); throw 'timeout (240s)' }
    [pscustomobject]@{ Exit = $p.ExitCode; Out = $o.Result; Err = $e.Result }
}

function Read-Result([string]$json) {
    $j = $json | ConvertFrom-Json
    if ($j -is [array]) { $j = @($j | Where-Object { $_.type -eq 'result' })[-1] }
    $u = $j.usage
    [pscustomobject]@{
        Total  = [int]$u.input_tokens + [int]$u.cache_creation_input_tokens + [int]$u.cache_read_input_tokens
        Turns  = [int]$j.num_turns
        Cost   = [double]$j.total_cost_usd
        IsErr  = [bool]$j.is_error
    }
}

function Get-Median([double[]]$v) { $s = $v | Sort-Object; $s[[int][math]::Floor(($s.Count - 1) / 2)] }

# ------------------------------------------------------------------ plano
$plan = foreach ($r in 1..$Reps) { foreach ($n in $names) { [pscustomobject]@{ Rep = $r; Name = $n; Argv = (Get-Argv $all[$n]) } } }
Write-Host "Variantes: $($names -join ', ')  ·  repetições: $Reps  ·  chamadas: $($plan.Count)  ·  pasta: $Cwd" -ForegroundColor Cyan
if ($DryRun) {
    foreach ($s in $plan | Where-Object Rep -eq 1) {
        $q = ($s.Argv | ForEach-Object { if ($_ -eq '' -or $_ -match '\s') { '"' + $_ + '"' } else { $_ } }) -join ' '
        Write-Host ("  {0,-20} claude {1}" -f $s.Name, $q)
    }
    Write-Host 'DryRun: nada foi executado.'
    return
}
if (-not $Yes) {
    $ans = Read-Host "Isto fará $($plan.Count) chamadas reais ao modelo (cada uma ~40k tokens de contexto, quase tudo cache). Continuar? [s/N]"
    if ($ans -notmatch '^[sSyY]') { Write-Host 'Cancelado.'; return }
}

# ------------------------------------------------------------------ execução (intercalada: rep1 de todas, rep2 de todas...)
$rows = @()
foreach ($s in $plan) {
    Write-Host ("  [{0}/{1}] {2}" -f $s.Rep, $Reps, $s.Name) -NoNewline
    try {
        $res = Invoke-Claude $s.Argv
        if ($res.Exit -ne 0 -or [string]::IsNullOrWhiteSpace($res.Out)) { throw "exit $($res.Exit): $($res.Err.Trim() | Select-Object -First 1)" }
        $r = Read-Result $res.Out
        $ok = (-not $r.IsErr) -and $r.Turns -le 1
        Write-Host ("  {0,8} tokens  {1}" -f $r.Total, $(if ($ok) { '' } else { "(descartada: turnos=$($r.Turns) erro=$($r.IsErr))" }))
        $rows += [pscustomobject]@{ Name = $s.Name; Rep = $s.Rep; Total = $r.Total; Cost = $r.Cost; Valid = $ok }
    } catch {
        Write-Host "  FALHOU: $($_.Exception.Message)" -ForegroundColor Red
        $rows += [pscustomobject]@{ Name = $s.Name; Rep = $s.Rep; Total = 0; Cost = 0; Valid = $false }
    }
}

# ------------------------------------------------------------------ resultado
$summary = foreach ($n in $names) {
    $v = @($rows | Where-Object { $_.Name -eq $n -and $_.Valid })
    if ($v.Count -eq 0) { [pscustomobject]@{ Variante = $n; Tokens = $null; N = 0 }; continue }
    [pscustomobject]@{ Variante = $n; Tokens = [int](Get-Median ($v.Total)); N = $v.Count; Spread = (($v.Total | Measure-Object -Maximum -Minimum) | ForEach-Object { $_.Maximum - $_.Minimum }) }
}
$base = ($summary | Where-Object Variante -eq 'baseline').Tokens
if (-not $base) { Write-Warning 'Baseline sem medições válidas; não há como calcular deltas.'; $summary | Format-Table | Out-String | Write-Host; return }

Write-Host ''
Write-Host ('{0,-20} {1,9} {2,9} {3,7} {4,14}' -f 'variante', 'tokens', 'Δ vs base', 'Δ %', 'Δ×turnos/sessão') -ForegroundColor Cyan
$out = foreach ($r in $summary) {
    if ($null -eq $r.Tokens) { Write-Host ('{0,-20} sem dados' -f $r.Variante); continue }
    $d = $r.Tokens - $base
    Write-Host ('{0,-20} {1,9} {2,9} {3,6:N0}% {4,14}' -f $r.Variante, $r.Tokens, $d, (100 * $d / $base), ($d * $TurnsPerSession))
    [pscustomobject]@{ variant = $r.Variante; tokens = $r.Tokens; delta = $d; spread = $r.Spread; runs = $r.N }
}
Write-Host "(Δ negativo = tokens que o componente removido custava por turno; Δ×turnos = tokens-turno poupados em uma sessão de $TurnsPerSession turnos)"
$noise = ($summary | Where-Object { $_.Spread } | Measure-Object -Property Spread -Maximum).Maximum
if ($noise) { Write-Host "Ruído observado entre repetições: até $noise tokens; diferenças menores que isso não são significativas." }

# validade: o baseline em -p deve ficar perto do 1º turno interativo medido por `tl context`
if (Get-Command tl -ErrorAction SilentlyContinue) {
    $m = [regex]::Match((& tl context 2>$null | Out-String), 'mediana (\d+)')
    if ($m.Success) {
        $med = [int]$m.Groups[1].Value
        $gap = [math]::Abs($base - $med) / $med
        Write-Host ("Sanidade: baseline -p = {0} · mediana interativa (tl context) = {1} · diferença {2:P0}" -f $base, $med, $gap) -ForegroundColor $(if ($gap -gt 0.3) { 'Yellow' } else { 'Green' })
        if ($gap -gt 0.3) { Write-Warning 'O modo -p difere bastante do interativo; trate os deltas como indicativos.' }
    }
}

$dir = Join-Path $HOME '.tokenlean'; New-Item -ItemType Directory -Force $dir | Out-Null
$file = Join-Path $dir ("ab-context-{0:yyyyMMdd-HHmmss}.json" -f (Get-Date))
@{ date = (Get-Date).ToString('o'); reps = $Reps; cwd = $Cwd; prompt = $Prompt; results = $out; raw = $rows } | ConvertTo-Json -Depth 6 | Set-Content $file -Encoding utf8
Write-Host "Resultados salvos em $file"
