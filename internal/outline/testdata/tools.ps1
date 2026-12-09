<#
.SYNOPSIS
  Tools.
#>
param([string]$Name)

function Get-Thing {
    param(
        [string]$Id
    )
    if ($Id) {
        "{$Id}"
    }
}

function Set-Thing { param($v) $v }

Function Remove-Thing
{
    'x'
}
