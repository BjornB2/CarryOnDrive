# Execute only inside a disposable Windows Server Core container; never on the host.
param([Parameter(Mandatory=$true)][ValidatePattern('^[a-fA-F0-9]{64}$')][string]$FixtureSHA256)
$ErrorActionPreference='Stop'; $ProgressPreference='SilentlyContinue'
$work='C:\cod-clean-kiwix'; $inputDir='C:\inputs'; $out='C:\results'
$required=@('MSVCP140.dll','VCRUNTIME140.dll','VCRUNTIME140_1.dll')
$report=[ordered]@{result='PENDING';scope='Native Windows Server Core container, not physical Windows desktop';systemVersion=[Environment]::OSVersion.Version.ToString();baselineAbsent=$false;unpatchedMissingDependency=$false;installerExit=$null;versionAfter=$false;syntheticArticleRead=$false;failureCategory=$null}
function Require-Hash([string]$Path,[string]$Expected) { if ((Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash -ine $Expected) { throw 'input-hash-mismatch' } }
function Run-Bounded([string]$Exe,[string[]]$Arguments,[int]$Seconds) {
 $i=New-Object Diagnostics.ProcessStartInfo; $i.FileName=$Exe; $i.Arguments=($Arguments -join ' '); $i.UseShellExecute=$false; $i.CreateNoWindow=$true; $i.ErrorDialog=$false; $i.WorkingDirectory=[IO.Path]::GetDirectoryName($Exe); $i.RedirectStandardOutput=$true; $i.RedirectStandardError=$true
 $p=New-Object Diagnostics.Process; $p.StartInfo=$i
 try { if (-not $p.Start()) { throw 'process-start-failed' }; if (-not $p.WaitForExit($Seconds*1000)) { $p.Kill(); $p.WaitForExit(); throw 'process-timeout' }; $stdout=$p.StandardOutput.ReadToEnd(); $stderr=$p.StandardError.ReadToEnd(); return @{Exit=$p.ExitCode;Hex=('0x{0:X8}' -f ([int64]$p.ExitCode -band 0xffffffffL));Out=$stdout;Err=$stderr} } finally { $p.Dispose() }
}
try {
 if (Test-Path -LiteralPath $work) { throw 'test-directory-not-pristine' }; New-Item -ItemType Directory -Path $work | Out-Null
 $baseline=@($required | ForEach-Object { [pscustomobject]@{Name=$_;Present=(Test-Path -LiteralPath (Join-Path ([Environment]::SystemDirectory) $_))} }); $report['baseline']=$baseline
 if (@($baseline | Where-Object { $_.Present }).Count -ne 0) { throw 'base-image-already-has-msvc-runtime' }; $report.baselineAbsent=$true
 $zip=Join-Path $inputDir 'kiwix-tools_win-x86_64-3.8.1.zip'; $redist=Join-Path $inputDir 'vc_redist.x64.exe'; $fixture=Join-Path $inputDir 'fixture.zim'
 Require-Hash $zip 'fcd01ed2b93e9a68632c7863c83b9f66bf64406a66357be1df7b8b75596f3e45'
 Require-Hash $redist '7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835'; Require-Hash $fixture $FixtureSHA256
 # Host checked Authenticode online before mounting exact pinned bytes read-only.
 $signatureReceipt=Get-Content -Raw -LiteralPath (Join-Path $inputDir 'signature-verification.json') | ConvertFrom-Json
 if ($signatureReceipt.signatureStatus -ne 'Valid' -or $signatureReceipt.signer -notmatch 'O=Microsoft Corporation' -or $signatureReceipt.redistSHA256 -ne '7aca0477c32519e54d888102ecf02495c8c05f83d61858a73bf75958ddc29835') { throw 'redist-signature-invalid' }
 $probe=Join-Path $inputDir 'reader-probe.exe'
 if (Test-Path -LiteralPath $probe) { $env:COD_TEST_EXPECT_VCREDIST='missing'; & $probe '-test.run=^TestWindowsPrerequisiteProbe$' '-test.v'; if ($LASTEXITCODE -ne 0) { throw 'app-preflight-did-not-detect-missing' }; $report['appDetectedMissing']=$true }
 $reader=Join-Path $work 'reader'; Expand-Archive -LiteralPath $zip -DestinationPath $reader
 foreach ($name in $required) { if (Test-Path -LiteralPath (Join-Path $reader $name)) { throw 'unexpected-msvc-in-unpatched-archive' } }
 $exe=Join-Path $reader 'kiwix-serve.exe'; $before=Run-Bounded $exe @('--version') 20; $report['beforeExit']=$before.Hex
 if ($before.Hex -ne '0xC0000135') { throw 'unpatched-baseline-not-missing-dll' }; $report.unpatchedMissingDependency=$true
 # Explicit CI-only acceptance of official installer terms; user launcher stays interactive.
 $installed=Run-Bounded $redist @('/install','/quiet','/norestart','/log',('"'+(Join-Path $work 'redist.log')+'"')) 180
 $report.installerExit=$installed.Exit; if ($installed.Exit -notin @(0,3010)) { throw 'redist-install-failed' }
 if (Test-Path -LiteralPath $probe) { $env:COD_TEST_EXPECT_VCREDIST='ready'; & $probe '-test.run=^TestWindowsPrerequisiteProbe$' '-test.v'; if ($LASTEXITCODE -ne 0) { throw 'app-preflight-not-ready-after-install' }; $report['appDetectedReadyAfterInstall']=$true }
 $after=Run-Bounded $exe @('--version') 20; if ($after.Exit -ne 0 -or $after.Out -notmatch '3\.8\.1') { throw 'kiwix-version-failed-after-redist' }; $report.versionAfter=$true
 $port=48763; $stdout=Join-Path $work 'kiwix.stdout'; $stderr=Join-Path $work 'kiwix.stderr'
 $p=Start-Process -FilePath $exe -ArgumentList @('--address=127.0.0.1',"--port=$port",'--urlRootLocation=/cod-smoke','--blockexternal','--nolibrarybutton',('"'+$fixture+'"')) -PassThru -WindowStyle Hidden -RedirectStandardOutput $stdout -RedirectStandardError $stderr
 try {
  $uri="http://127.0.0.1:$port/cod-smoke/content/fixture/fixture/article"; $deadline=(Get-Date).AddSeconds(30); $body=$null
  while ((Get-Date) -lt $deadline) {
   if ($p.HasExited) { throw 'kiwix-exited-before-article' }
   try { $response=Invoke-WebRequest -UseBasicParsing -Uri $uri -TimeoutSec 2; if ($response.StatusCode -eq 200) { $body=$response.Content; break } } catch { Start-Sleep -Milliseconds 100 }
  }
  if ($null -eq $body -or -not $body.Contains('CarryOnDrive clean Windows reader test 2026.')) { throw 'synthetic-article-not-served' }; $report.syntheticArticleRead=$true
 } finally { if (-not $p.HasExited) { Stop-Process -Id $p.Id -Force }; $p.Dispose() }
 $report.result='PASS'
} catch {
 $report.result='FAIL'; $known=@('input-hash-mismatch','process-start-failed','process-timeout','test-directory-not-pristine','base-image-already-has-msvc-runtime','redist-signature-invalid','unexpected-msvc-in-unpatched-archive','unpatched-baseline-not-missing-dll','redist-install-failed','kiwix-version-failed-after-redist','kiwix-exited-before-article','synthetic-article-not-served')
 $category=$_.Exception.Message; $report.failureCategory=if ($category -in $known) { $category } else { 'test-harness-error' }
} finally { New-Item -ItemType Directory -Force -Path $out | Out-Null; $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath (Join-Path $out 'clean-windows-result.json') -Encoding UTF8 }
if ($report.result -ne 'PASS') { exit 1 }
