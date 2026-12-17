# Run `. .\env.ps1` in the current PowerShell session.
$localDir = Join-Path $PSScriptRoot '.local'
if (-not (Test-Path "$localDir\go\bin\go.exe")) { throw 'Run .\setup.ps1 first.' }
$env:GOROOT = "$localDir\go"
$env:GOPATH = "$localDir\gopath"
$env:GOMODCACHE = "$env:GOPATH\pkg\mod"
$env:GOCACHE = "$localDir\go-cache"
$env:GOBIN = "$env:GOPATH\bin"
$env:GOTMPDIR = "$localDir\tmp"
foreach ($bin in @("$env:GOROOT\bin", $env:GOBIN)) {
    if (($env:Path -split ';') -notcontains $bin) { $env:Path = "$bin;$env:Path" }
}
