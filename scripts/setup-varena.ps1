$ErrorActionPreference = "Stop"

$RootDir = Split-Path -Parent $PSScriptRoot
Set-Location $RootDir

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    Write-Error "[varena error] Go 1.22+ is required. Install Go from https://go.dev/dl/ and retry."
    exit 1
}

Write-Host "[varena] Installing CLI globally..." -ForegroundColor Cyan
go mod tidy
go install -ldflags="-s -w" .

$GoBin = (go env GOBIN).Trim()
if ([string]::IsNullOrWhiteSpace($GoBin)) {
    $GoPath = (go env GOPATH).Trim()
    $GoBin = Join-Path $GoPath "bin"
}

# Ensure GoBin is in the user's persistent PATH and current session PATH
$UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
$PathEntries = @()
if (-not [string]::IsNullOrWhiteSpace($UserPath)) {
    $PathEntries = $UserPath -split ";" | Where-Object { -not [string]::IsNullOrWhiteSpace($_) }
}

$NormalizedGoBin = $GoBin.TrimEnd("\")
$InUserPath = $PathEntries | Where-Object { $_.TrimEnd("\") -ieq $NormalizedGoBin }
if (-not $InUserPath) {
    $NewUserPath = if ($PathEntries.Count -gt 0) { ($PathEntries + $GoBin) -join ";" } else { $GoBin }
    [Environment]::SetEnvironmentVariable("Path", $NewUserPath, "User")
    Write-Host "[OK] Added $GoBin to User PATH." -ForegroundColor Green
}

$SessionEntries = ($env:PATH -split ";") | Where-Object { $_.TrimEnd("\") -ieq $NormalizedGoBin }
if (-not $SessionEntries) {
    $env:PATH = "$GoBin;$env:PATH"
}

$VarenaExe = Join-Path $GoBin "varena.exe"
if (Test-Path $VarenaExe) {
    Write-Host "[varena] Syncing skills & personas to ~/.varena/vault/..." -ForegroundColor Cyan
    & $VarenaExe setup --vault-only
}
Write-Host "[OK] varena installed at: $VarenaExe" -ForegroundColor Green
Write-Host "Optional: run 'varena setup --global --set rit=YourName,...' (or '/varena setup-global' in chat) to customize your agent roster across all projects." -ForegroundColor Yellow
Write-Host "Run 'varena init' inside any project to scaffold .varena/, docs/, vdocs/, and local rules." -ForegroundColor Cyan
