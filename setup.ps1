# Windows x64. Keep all tools, downloads and generated data inside this checkout.
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
$localDir = Join-Path $PSScriptRoot '.local'
New-Item -ItemType Directory -Force -Path '.local/tmp', '.local/data', '.local/logs' | Out-Null

function Install-Archive($target, $binary, $url, $hash, $members = @()) {
    if (Test-Path -LiteralPath ".local/$target/$binary") { return }
    $archive = ".local/tmp/$target.archive"
    $algorithm = if ($hash.Length -eq 128) { 'SHA512' } else { 'SHA256' }
    Write-Host "Downloading $target ..."
    curl.exe -fL --retry 3 --connect-timeout 20 -o $archive $url
    if ($LASTEXITCODE -or (Get-FileHash $archive -Algorithm $algorithm).Hash -ne $hash) {
        throw "Download or checksum failed: $target"
    }
    New-Item -ItemType Directory -Force -Path ".local/$target" | Out-Null
    tar.exe -xf $archive -C ".local/$target" --strip-components 1 @members
    if ($LASTEXITCODE -or !(Test-Path -LiteralPath ".local/$target/$binary")) {
        throw "Extraction failed: $target"
    }
    Remove-Item -LiteralPath $archive
}

Install-Archive go bin/go.exe 'https://dl.google.com/go/go1.26.12.windows-amd64.zip' `
    '9c7ccefaccc9865cc5493fb02f6eddc053d45acbc6e86f30ab6c400613d7fcf4'
. .\env.ps1
go mod download
if ($LASTEXITCODE) { throw 'go mod download failed' }
go mod verify
if ($LASTEXITCODE) { throw 'go mod verify failed' }
go install github.com/magefile/mage
if ($LASTEXITCODE) { throw 'Mage installation failed' }

Install-Archive mongo bin/mongod.exe 'https://fastdl.mongodb.org/windows/mongodb-windows-x86_64-7.0.26.zip' `
    '9ec43d80342ad0c447c62ff2a3f87a1c36258426b0dcd43e8a875b0bc6d60b56' @('*bin/mongod.exe', '*LICENSE*', '*THIRD-PARTY*')
Install-Archive redis redis-server.exe 'https://github.com/redis-windows/redis-windows/releases/download/7.0.15/Redis-7.0.15-Windows-x64-msys2.zip' `
    '1f944c5d4b0354dbae053f28fe78da0583906fa1a1b49eb9f2257639974cf477'
Install-Archive etcd etcd.exe 'https://github.com/etcd-io/etcd/releases/download/v3.5.21/etcd-v3.5.21-windows-amd64.zip' `
    '36fbf1ba0bff59a06ea994cac266fa855b2d06bc07ff0a2daf9a4b112b0afa24'
Install-Archive java bin/java.exe 'https://github.com/adoptium/temurin17-binaries/releases/download/jdk-17.0.21.1%2B2/OpenJDK17U-jre_x64_windows_hotspot_17.0.21.1_2.zip' `
    '739d8f2fd286dc2736d55cc8c9260980baefd275ad48cda242335bb0f08e0795'
Install-Archive kafka362 libs/kafka_2.13-3.6.2.jar 'https://repo.huaweicloud.com/apache/kafka/3.6.2/kafka_2.13-3.6.2.tgz' `
    'e5d5935df6e687898e71e583e8ea376275c6fbac2e7872e78f7c55ab2528485582362e3778678600c5368384437c1da6b3d612a748917f4b294c06ea160173ee'

# Build the pinned MinIO release outside the learning module, using Go's checksum database.
if (!(Test-Path .local/minio.exe)) {
    $src = go mod download -json github.com/minio/minio@v0.0.0-20240113075303-993d96feef0e | ConvertFrom-Json
    if ($LASTEXITCODE -or $src.Sum -cne 'h1:oV0+dTqd35WlP5TvKJRJYB+AjjLzhXxGOKka6/te/cg=') { throw 'MinIO source verification failed' }
    $flags = '-s -w -X github.com/minio/minio/cmd.Version=2024-01-13T07:53:03Z -X github.com/minio/minio/cmd.ReleaseTag=RELEASE.2024-01-13T07-53-03Z -X github.com/minio/minio/cmd.CommitID=993d96feef0e6b93d963932a66e2a50d3157575e'
    go build -C $src.Dir -p 8 -o "$localDir\minio.exe" -ldflags $flags .
    if ($LASTEXITCODE) { throw 'MinIO build failed' }
}

function New-Password {
    $bytes = New-Object byte[] 24
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    [BitConverter]::ToString($bytes).Replace('-', '')
}
foreach ($service in 'mongodb', 'redis', 'minio') {
    $path = "config/$service.yml"
    if (!(Test-Path $path)) {
        $template = Get-Content -Raw "config/$service.example.yml"
        $template.Replace('__LOCAL_PASSWORD__', (New-Password)) | Set-Content -NoNewline -Encoding Ascii $path
    }
}
if (!(Test-Path .local/mongo-admin.txt)) {
    New-Password | Set-Content -NoNewline -Encoding Ascii .local/mongo-admin.txt
}
Write-Host 'Ready. In PowerShell, run: . .\env.ps1'
