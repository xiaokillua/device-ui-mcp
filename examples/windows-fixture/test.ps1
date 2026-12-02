$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$os = Get-CimInstance Win32_OperatingSystem
Write-Host "OS: $($os.Caption) build $($os.BuildNumber); runner session $((Get-Process -Id $PID).SessionId); interactive $([Environment]::UserInteractive)"
if ($os.Caption -notmatch 'Windows 11') { throw 'A Windows 11 client OS is required' }
$root = Join-Path $env:RUNNER_TEMP 'native-windows'
New-Item -Type Directory -Path $root | Out-Null
$archive = Join-Path $root 'driver.tgz'
Invoke-WebRequest 'https://github.com/vercel-labs/agent-desktop/releases/download/v1.4.0/agent-desktop-v1.4.0-aarch64-pc-windows-msvc.tar.gz' -OutFile $archive
if ((Get-FileHash $archive).Hash -ne 'acc9a548e0363799fb23db382f8347b2bc8f7942bbd000cd97942ab724658bb7') { throw 'Unexpected driver digest' }
tar -xzf $archive -C $root
$env:NATIVE_DRIVER = Join-Path $root 'agent-desktop.exe'
$env:NATIVE_CLI = Join-Path $root 'device-ui-mcp.exe'
go build -o $env:NATIVE_CLI ./cmd/device-ui-mcp
$fixture = Join-Path $root 'DeviceUiRecords.exe'
$compiler = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$source = Join-Path $PSScriptRoot 'Records.cs'
& $compiler /nologo /target:winexe "/out:$fixture" /reference:System.Windows.Forms.dll $source
$form = Start-Process $fixture -PassThru
try {
    $null = $form.WaitForInputIdle(8000)
    $shell = New-Object -ComObject WScript.Shell
    $env:DEVICE_UI_NATIVE = 'desktop'
    $env:NATIVE_APP = 'DeviceUiRecords'
    # Look up the target by our own fixture PID; never select another window.
    for ($i = 0; $i -lt 12; $i++) {
        if ($form.HasExited) { throw "Fixture exited: $($form.ExitCode)" }
        $activated = $shell.AppActivate([int]$form.Id)
        Start-Sleep -Milliseconds 350
        $windows = & $env:NATIVE_DRIVER list-windows | ConvertFrom-Json
        $match = @($windows.data | Where-Object { $_.pid -eq $form.Id })
        if ($match.Count -eq 1 -and $match[0].app_name) {
            $env:NATIVE_APP = $match[0].app_name
            Write-Host "Fixture listed as $env:NATIVE_APP; focused=$($match[0].is_focused); activation=$activated"
            if ($match[0].is_focused) { break }
            if ($i -eq 1) {
                try {
                    & $env:NATIVE_DRIVER --headed focus-window "--window-id=$($match[0].id)"
                } catch {
                    Write-Host "The native driver could not confirm activation of the fixture."
                }
            }
        } elseif ($i -eq 11) {
            Write-Host "Fixture not listed; main window=$($form.MainWindowHandle); activation=$activated; driver OK=$($windows.ok)"
        }
        Start-Sleep -Seconds 1
    }
    Write-Host "Fixture target: $env:NATIVE_APP"
    go test ./internal/protocol -run '^TestHostedNativeForm$' -v -count=1 -timeout 4m
} finally {
    if (-not $form.HasExited) { $form.Kill() }
}
