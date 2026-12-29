# CI-only host wrapper. No executable installer is run on the host.
param([Parameter(Mandatory=$true)][string]$FixtureZim,[Parameter(Mandatory=$true)][ValidatePattern('^[a-fA-F0-9]{64}$')][string]$FixtureSHA256,[string]$OutputDirectory,[string]$ReaderProbe)
$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'
if (-not $OutputDirectory) { $OutputDirectory=Join-Path $env:RUNNER_TEMP 'cod-clean-windows-results' }
$stage=Join-Path $env:RUNNER_TEMP ('cod-clean-windows-inputs-'+[Guid]::NewGuid().ToString('N'))
$image='mcr.microsoft.com/windows/servercore@sha256:cc15688f7b59064f06dbeeb79b065a5901bd995842606fd12c9ddf0a029f80ee'
$redistSHA='7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835'
$redistURL='https://download.visualstudio.microsoft.com/download/pr/c5d455ba-0384-409f-a5c4-c8faba4b0205/7ACA0477C32519E54D888102ECF02495C8C05F83D61858A73BF75958DDC29835/VC_redist.x64.exe'
function Require-Hash([string]$Path,[string]$Expected) { if ((Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash -ine $Expected) { throw 'input-hash-mismatch' } }
$svc=Get-Service -Name docker -ErrorAction SilentlyContinue
if ($svc -and $svc.Status -ne 'Running') { Start-Service -Name docker; Start-Sleep -Seconds 3 }
$info=& docker info --format '{{.OSType}}'; if ($LASTEXITCODE -ne 0 -or -not $info -or $info.Trim() -ne 'windows') { throw 'native-windows-docker-daemon-required' }
New-Item -ItemType Directory -Path $stage | Out-Null; New-Item -ItemType Directory -Force -Path $OutputDirectory | Out-Null
try {
 Require-Hash $FixtureZim $FixtureSHA256; Copy-Item -LiteralPath $FixtureZim -Destination (Join-Path $stage 'fixture.zim')
 if ($ReaderProbe) { Copy-Item -LiteralPath $ReaderProbe -Destination (Join-Path $stage 'reader-probe.exe') }
 $zip=Join-Path $stage 'kiwix-tools_win-x86_64-3.8.1.zip'
 Invoke-WebRequest -UseBasicParsing -Uri 'https://download.kiwix.org/release/kiwix-tools/kiwix-tools_win-x86_64-3.8.1.zip' -OutFile $zip -TimeoutSec 120 -MaximumRedirection 5
 Require-Hash $zip 'fcd01ed2b93e9a68632c7863c83b9f66bf64406a66357be1df7b8b75596f3e45'
 $redist=Join-Path $stage 'vc_redist.x64.exe'; Invoke-WebRequest -UseBasicParsing -Uri $redistURL -OutFile $redist -TimeoutSec 120 -MaximumRedirection 0; Require-Hash $redist $redistSHA
 if ($ReaderProbe) { $env:COD_TEST_VCREDIST_PATH=$redist; & $ReaderProbe '-test.run=^TestOfficialVCRedistSignature$' '-test.v'; if ($LASTEXITCODE -ne 0) { throw 'app-signature-check-failed' }; Remove-Item Env:COD_TEST_VCREDIST_PATH }
 $s=Get-AuthenticodeSignature -LiteralPath $redist; if ($s.Status -ne 'Valid' -or $s.SignerCertificate.Subject -notmatch 'O=Microsoft Corporation') { throw 'redist-signature-invalid' }
 if ((Get-Item -LiteralPath $redist).Length -ne 18863152) { throw 'redist-size-mismatch' }
 Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'container-smoke.ps1') -Destination (Join-Path $stage 'container-smoke.ps1')
 [ordered]@{image=$image;redistSHA256=$redistSHA;signatureStatus=[string]$s.Status;signer=$s.SignerCertificate.Subject;fixtureSHA256=$FixtureSHA256;executedOnHost=$false} | ConvertTo-Json | Set-Content -LiteralPath (Join-Path $OutputDirectory 'host-verification.json') -Encoding UTF8
 Copy-Item -LiteralPath (Join-Path $OutputDirectory 'host-verification.json') -Destination (Join-Path $stage 'signature-verification.json')
 & docker pull $image; if ($LASTEXITCODE -ne 0) { throw 'official-image-pull-failed' }
 & docker run --rm --isolation process --network none --mount "type=bind,source=$stage,target=C:\inputs,readonly" --mount "type=bind,source=$OutputDirectory,target=C:\results" $image powershell.exe -NoLogo -NoProfile -NonInteractive -ExecutionPolicy Bypass -File C:\inputs\container-smoke.ps1 -FixtureSHA256 $FixtureSHA256
 if ($LASTEXITCODE -ne 0) { throw 'clean-windows-container-smoke-failed' }
 $result=Get-Content -Raw -LiteralPath (Join-Path $OutputDirectory 'clean-windows-result.json') | ConvertFrom-Json
 if ($result.result -ne 'PASS') { throw 'clean-windows-container-result-not-pass' }
} finally { Remove-Item -LiteralPath $stage -Force -Recurse -ErrorAction SilentlyContinue }
