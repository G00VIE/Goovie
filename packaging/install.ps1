$ErrorActionPreference = "Stop"

$Repo = "G00VIE/Goovie"
$InstallDir = if ($env:GOOVIE_INSTALL_DIR) { $env:GOOVIE_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA "Goovie\bin" }
$Version = if ($env:GOOVIE_VERSION) { $env:GOOVIE_VERSION } else { "latest" }

if ($Version -eq "latest") {
    $Release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers @{ "User-Agent" = "Goovie-Installer" }
    $Tag = $Release.tag_name
} else {
    $Tag = if ($Version.StartsWith("v")) { $Version } else { "v$Version" }
}

$Ver = $Tag.TrimStart("v")
$Archive = "goovie_${Ver}_windows_amd64.zip"
$BaseUrl = "https://github.com/$Repo/releases/download/$Tag"

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("goovie-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $TmpDir -Force | Out-Null

try {
    $ZipPath = Join-Path $TmpDir $Archive
    $SumPath = Join-Path $TmpDir "checksums.txt"

    Write-Host "Downloading Goovie $Tag (windows/amd64)..."
    Invoke-WebRequest -Uri "$BaseUrl/$Archive" -OutFile $ZipPath
    Invoke-WebRequest -Uri "$BaseUrl/checksums.txt" -OutFile $SumPath

    $ExpectedLine = Get-Content $SumPath | Where-Object { $_ -match "\s+$Archive$" } | Select-Object -First 1
    if ($ExpectedLine) {
        $Expected = ($ExpectedLine -split "\s+")[0].ToLower()
        $Actual = (Get-FileHash -Path $ZipPath -Algorithm SHA256).Hash.ToLower()
        if ($Actual -ne $Expected) {
            throw "SHA256 mismatch! Expected $Expected, got $Actual"
        }
        Write-Host "Verified SHA256 checksum."
    }

    Expand-Archive -Path $ZipPath -DestinationPath $TmpDir -Force
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Copy-Item -Path (Join-Path $TmpDir "goovie.exe") -Destination (Join-Path $InstallDir "goovie.exe") -Force

    $UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if ($UserPath -notlike "*$InstallDir*") {
        $NewUserPath = if ([string]::IsNullOrWhiteSpace($UserPath)) { $InstallDir } else { "$UserPath;$InstallDir" }
        [Environment]::SetEnvironmentVariable("Path", $NewUserPath, "User")
        Write-Host "Added $InstallDir to your User PATH. You can run 'goovie' right away."
    }
    if ($env:Path -notlike "*$InstallDir*") {
        $env:Path = "$InstallDir;$env:Path"
    }

    & (Join-Path $InstallDir "goovie.exe") --version
} finally {
    Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
