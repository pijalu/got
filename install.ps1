# Copyright (C) 2026 Pierre Poissinger
# SPDX-License-Identifier: GPL-3.0-or-later

[CmdletBinding()]
param(
	[string]$Version = $env:GOT_VERSION,
	[string]$InstallDir = $env:GOT_INSTALL_DIR,
	[string]$DataDir = $env:GOT_DATA_DIR,
	[string]$ReleaseBaseUrl = $env:GOT_RELEASE_BASE_URL,
	[switch]$NoPathUpdate = ($env:GOT_NO_PATH_UPDATE -eq '1')
)

Set-StrictMode -Version 2.0
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

if ([string]::IsNullOrWhiteSpace($ReleaseBaseUrl)) {
	$ReleaseBaseUrl = 'https://github.com/pijalu/got/releases'
}
$ReleaseBaseUrl = $ReleaseBaseUrl.TrimEnd('/')
if ([string]::IsNullOrWhiteSpace($InstallDir)) {
	$InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\got\bin'
}
if ([string]::IsNullOrWhiteSpace($DataDir)) {
	$DataDir = Join-Path $env:LOCALAPPDATA 'Programs\got\share'
}

$architecture = $env:PROCESSOR_ARCHITECTURE
if (-not [string]::IsNullOrWhiteSpace($env:PROCESSOR_ARCHITEW6432)) {
	$architecture = $env:PROCESSOR_ARCHITEW6432
}
switch ($architecture) {
	'AMD64' { $arch = 'amd64' }
	'ARM64' { $arch = 'arm64' }
	default { throw "install.ps1: unsupported CPU architecture: $architecture" }
}

function Get-LatestVersion([string]$BaseUrl) {
	$response = Invoke-WebRequest -Uri "$BaseUrl/latest" -UseBasicParsing
	$property = $response.BaseResponse.PSObject.Properties['ResponseUri']
	if ($null -ne $property) {
		$finalUri = $property.Value
	} else {
		$finalUri = $response.BaseResponse.RequestMessage.RequestUri
	}
	return $finalUri.AbsolutePath.TrimEnd('/').Split('/')[-1]
}

if ([string]::IsNullOrWhiteSpace($Version)) {
	$Version = Get-LatestVersion $ReleaseBaseUrl
}
if ($Version -notmatch '^v[0-9]+\.[0-9]+\.[0-9]+([.-][0-9A-Za-z.-]+)?$') {
	throw "install.ps1: invalid release version: $Version"
}

$bundle = "got-$Version-windows-$arch"
$archiveName = "$bundle.zip"
$downloadDir = Join-Path ([IO.Path]::GetTempPath()) ("got-install-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $downloadDir | Out-Null

try {
	$archivePath = Join-Path $downloadDir $archiveName
	$checksumsPath = Join-Path $downloadDir 'SHA256SUMS'
	Invoke-WebRequest -Uri "$ReleaseBaseUrl/download/$Version/$archiveName" -OutFile $archivePath -UseBasicParsing
	Invoke-WebRequest -Uri "$ReleaseBaseUrl/download/$Version/SHA256SUMS" -OutFile $checksumsPath -UseBasicParsing

	$escapedName = [regex]::Escape($archiveName)
	$matches = @(Get-Content -LiteralPath $checksumsPath | Where-Object {
		$_ -match "^[0-9A-Fa-f]{64}\s+\*?$escapedName$"
	})
	if ($matches.Count -ne 1) {
		throw "install.ps1: SHA256SUMS has no single valid entry for $archiveName"
	}
	$expected = ($matches[0] -split '\s+')[0].ToLowerInvariant()
	$actual = (Get-FileHash -LiteralPath $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
	if ($actual -ne $expected) {
		throw "install.ps1: checksum mismatch for $archiveName"
	}

	$extractDir = Join-Path $downloadDir 'extract'
	New-Item -ItemType Directory -Path $extractDir | Out-Null
	Expand-Archive -LiteralPath $archivePath -DestinationPath $extractDir -Force
	$bundleDir = Join-Path $extractDir $bundle
	$programs = @('got.exe', 'git-remote-got.exe', 'got-relay.exe')
	foreach ($program in $programs) {
		if (-not (Test-Path -LiteralPath (Join-Path $bundleDir $program) -PathType Leaf)) {
			throw "install.ps1: release archive is missing $program"
		}
	}
	foreach ($path in @('LICENSE', 'README.md', 'third_party')) {
		if (-not (Test-Path -LiteralPath (Join-Path $bundleDir $path))) {
			throw "install.ps1: release archive is missing $path"
		}
	}

	New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
	New-Item -ItemType Directory -Path $DataDir -Force | Out-Null
	$InstallDir = [IO.Path]::GetFullPath($InstallDir)
	$DataDir = [IO.Path]::GetFullPath($DataDir)
	foreach ($program in $programs) {
		Copy-Item -LiteralPath (Join-Path $bundleDir $program) -Destination (Join-Path $InstallDir $program) -Force
	}
	foreach ($path in @('LICENSE', 'README.md', 'third_party')) {
		Copy-Item -LiteralPath (Join-Path $bundleDir $path) -Destination $DataDir -Recurse -Force
	}

	$reported = & (Join-Path $InstallDir 'got.exe') version
	if ($LASTEXITCODE -ne 0 -or $reported -ne "got $Version") {
		throw "install.ps1: installed got reports '$reported', expected 'got $Version'"
	}

	function Test-PathEntry([string]$PathValue, [string]$Directory) {
		$normalized = $Directory.TrimEnd('\')
		return [bool]@($PathValue -split ';' | Where-Object { $_.TrimEnd('\') -ieq $normalized })
	}

	if (-not $NoPathUpdate) {
		$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
		if (-not (Test-PathEntry $userPath $InstallDir)) {
			$newUserPath = $InstallDir
			if (-not [string]::IsNullOrWhiteSpace($userPath)) {
				$newUserPath = "$userPath;$InstallDir"
			}
			[Environment]::SetEnvironmentVariable('Path', $newUserPath, 'User')
		}
		if (-not (Test-PathEntry $env:Path $InstallDir)) {
			$env:Path = "$InstallDir;$env:Path"
		}
	} else {
		Write-Output "Add $InstallDir to PATH for future shells."
	}
	Write-Output "got $Version installed in $InstallDir"
	Write-Output "license and third-party notices: $DataDir"
} finally {
	if (Test-Path -LiteralPath $downloadDir) {
		Remove-Item -LiteralPath $downloadDir -Recurse -Force
	}
}
