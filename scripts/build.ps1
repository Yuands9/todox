param([string]$Go = 'go', [string]$Version = '', [switch]$Preview)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$stagedExe = $null
Push-Location -LiteralPath $root
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    $dist = Join-Path $root 'dist'
    $product = 'TodoX'
    if ($Preview) {
        $dist = Join-Path $dist 'preview'
        $product = 'TodoX-Preview'
    }
    New-Item -ItemType Directory -Path $dist -Force | Out-Null

    $exe = Join-Path $dist "$product.exe"
    $stagedExe = Join-Path $dist ("TodoX-build-{0}.exe" -f [Guid]::NewGuid().ToString('N'))
    $buildDate = Get-Date -Format 'yyyy-MM-dd'
    $buildFlags = "-s -w -H windowsgui -X main.todoBuild=$buildDate"
    if ($Preview) {
        $buildFlags += ' -X main.todoPreview=1'
    }
    if ($Version -eq '') {
        $versionLine = Select-String -LiteralPath (Join-Path $root 'cmd/todox/releases.go') -Pattern '^var todoVersion = "([0-9.]+)"$'
        if (-not $versionLine) { throw 'Could not read the TodoX version' }
        $Version = $versionLine.Matches[0].Groups[1].Value
    }
    if ($Version -notmatch '^\d+\.\d+\.\d+$') { throw 'Version must use X.Y.Z format' }
    $buildFlags += " -X main.todoVersion=$Version"
    & $Go build -trimpath -ldflags $buildFlags -o $stagedExe ./cmd/todox
    if ($LASTEXITCODE -ne 0) { throw 'TodoX build failed' }
    try {
        $env:GOOS = (& $Go env GOHOSTOS)
        $env:GOARCH = (& $Go env GOHOSTARCH)
        & $Go run ./tools/package -version $Version -name $product $stagedExe
        if ($LASTEXITCODE -ne 0) { throw 'TodoX resource packaging failed' }
    } finally {
        $env:GOOS = 'windows'
        $env:GOARCH = 'amd64'
    }
    Move-Item -LiteralPath $stagedExe -Destination $exe -Force

    $notices = Join-Path $dist 'THIRD-PARTY-NOTICES.txt'
    $modules = & $Go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/todox
    if ($LASTEXITCODE -ne 0) { throw 'Go dependency listing failed' }
    $goRoot = & $Go env GOROOT
    if ($LASTEXITCODE -ne 0) { throw 'Go toolchain directory is unavailable' }
    $modules = @($modules | Where-Object { $_ } | Sort-Object -Unique) + "Go standard library||$goRoot"
    $licenseNames = @('LICENSE','LICENSE.txt','LICENSE.md','LICENSE-MIT','LICENSE-APACHE','COPYING','NOTICE','NOTICE.txt','THIRD_PARTY_NOTICES.md')
    $sections = foreach ($module in $modules) {
        $name, $version, $directory = $module -split '\|', 3
        "`n===== $name $version ====="
        foreach ($licenseName in $licenseNames) {
            $licensePath = Join-Path $directory $licenseName
            if (Test-Path -LiteralPath $licensePath -PathType Leaf) {
                "`n--- $licenseName ---"
                Get-Content -LiteralPath $licensePath -Raw -Encoding UTF8
            }
        }
    }
    $providerLicense = Join-Path $root 'cmd/todox/assets/ai-providers/LICENSE.txt'
    $sections += "`n===== AI provider icons ====="
    $sections += Get-Content -LiteralPath $providerLicense -Raw -Encoding UTF8
    $sections += "`n===== Pinyin search data (go-pinyin v0.21.0) ====="
    $sections += Get-Content -LiteralPath (Join-Path $root 'cmd/todox/assets/pinyin-LICENSE.txt') -Raw -Encoding UTF8
    [System.IO.File]::WriteAllLines($notices, [string[]]$sections, [System.Text.Encoding]::UTF8)

    $archive = Join-Path $dist "$product-windows-x64.zip"
    Compress-Archive -LiteralPath @($exe, (Join-Path $root 'README.md'), (Join-Path $root 'README.en.md'), $notices) -DestinationPath $archive -Force
    Get-FileHash -LiteralPath $archive -Algorithm SHA256
} finally {
    if ($stagedExe -and (Test-Path -LiteralPath $stagedExe)) {
        Remove-Item -LiteralPath $stagedExe -Force
    }
    Pop-Location
}
