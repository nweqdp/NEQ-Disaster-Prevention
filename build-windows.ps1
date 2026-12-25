$ErrorActionPreference = 'Stop'
Push-Location -LiteralPath $PSScriptRoot
try {
    npm ci
    if ($LASTEXITCODE -ne 0) { throw 'Dependency installation failed.' }
    npm run build:go
    if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed.' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $bundle = Join-Path $PSScriptRoot 'desktop/frontend_bundle.zip'
    $staging = "$bundle.$([guid]::NewGuid()).tmp"
    $archive = [IO.Compression.ZipFile]::Open($staging, [IO.Compression.ZipArchiveMode]::Create)
    try {
        foreach ($directory in 'web-dist', 'config') {
            foreach ($file in (Get-ChildItem -LiteralPath $directory -Recurse -File)) {
                $entry = $file.FullName.Substring($PSScriptRoot.Length + 1).Replace('\','/')
                [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $file.FullName, $entry) | Out-Null
            }
        }
    } finally {
        $archive.Dispose()
    }
    Move-Item -LiteralPath $staging -Destination $bundle -Force
    Set-Location -LiteralPath 'desktop'
    wails build -s -m -nosyncgomod -skipbindings -platform windows/amd64
    if ($LASTEXITCODE -ne 0) { throw 'Wails build failed.' }
} finally {
    Pop-Location
}
