param(
    [ValidateSet('amd64', 'arm64')]
    [string] $Architecture = 'amd64',
    [string] $OutputDirectory = (Join-Path $PSScriptRoot '../release')
)

$ErrorActionPreference = 'Stop'
$backend = Join-Path $PSScriptRoot '../backend'
$frontend = Join-Path $PSScriptRoot '../frontend'
$destination = (New-Item -ItemType Directory -Force -Path $OutputDirectory).FullName
$tempBootstrap = Join-Path $destination ('bootstrap-' + [Guid]::NewGuid().ToString('N'))

Push-Location $backend
try {
    $previousGoos = $env:GOOS
    $previousGoarch = $env:GOARCH
    $previousCgo = $env:CGO_ENABLED
    try {
        $env:GOOS = 'linux'
        $env:GOARCH = $Architecture
        $env:CGO_ENABLED = '0'
        go build -trimpath -o (Join-Path $destination 'urbanpulse-api') ./cmd/api
        if ($LASTEXITCODE -ne 0) { throw 'API build failed' }
        go build -trimpath -o (Join-Path $destination 'urbanpulse-admin') ./cmd/adminctl
        if ($LASTEXITCODE -ne 0) { throw 'Admin CLI build failed' }
        go build -trimpath -o $tempBootstrap ./cmd/processor
        if ($LASTEXITCODE -ne 0) { throw 'Processor build failed' }
    } finally {
        $env:GOOS = $previousGoos
        $env:GOARCH = $previousGoarch
        $env:CGO_ENABLED = $previousCgo
    }
    go run ./cmd/packlambda $tempBootstrap (Join-Path $destination 'urbanpulse-processor.zip')
    if ($LASTEXITCODE -ne 0) { throw 'Processor packaging failed' }
} finally {
    if (Test-Path -LiteralPath $tempBootstrap) { Remove-Item -LiteralPath $tempBootstrap }
    Pop-Location
}

Push-Location $frontend
try {
    bun install --frozen-lockfile --ignore-scripts
    if ($LASTEXITCODE -ne 0) { throw 'Frontend frozen install failed' }
    bun run lint
    if ($LASTEXITCODE -ne 0) { throw 'Frontend type checking failed' }
    bun run build
    if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed' }
    Compress-Archive -Path 'dist/*' -DestinationPath (Join-Path $destination 'urbanpulse-web.zip') -Force
} finally { Pop-Location }

$outputs = 'urbanpulse-api', 'urbanpulse-admin', 'urbanpulse-processor.zip', 'urbanpulse-web.zip'
$outputs | ForEach-Object {
    $hash = Get-FileHash -LiteralPath (Join-Path $destination $_) -Algorithm SHA256
    '{0}  {1}' -f $hash.Hash.ToLowerInvariant(), $_
} | Set-Content -LiteralPath (Join-Path $destination 'SHA256SUMS') -Encoding Ascii
Write-Output "Built Linux $Architecture artifacts in $destination"
