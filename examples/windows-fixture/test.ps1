param([switch]$ManualFocus)

$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $true
$os = Get-CimInstance Win32_OperatingSystem
Write-Host "OS: $($os.Caption) build $($os.BuildNumber); runner session $((Get-Process -Id $PID).SessionId); interactive $([Environment]::UserInteractive)"
$hostArch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
$target = $env:NATIVE_WINDOWS_TARGET
if (-not $target) { $target = if ($hostArch -eq 'X64') { 'win11-x64' } else { 'win11-arm' } }
$drivers = @{
    Arm64 = @('aarch64', 'acc9a548e0363799fb23db382f8347b2bc8f7942bbd000cd97942ab724658bb7', 'arm64')
    X64   = @('x86_64', 'd06458d3780ff3e39816940d863e3e81cb3b5150ce35d9da482b36f0f832dcad', 'amd64')
}
switch ($target) {
    'win11-arm'        { $requiredHost = 'Arm64'; $binary = 'Arm64' }
    'win11-x64-on-arm' { $requiredHost = 'Arm64'; $binary = 'X64' }
    'win11-x64'        { $requiredHost = 'X64';   $binary = 'X64' }
    'server-x64'       { $requiredHost = 'X64';   $binary = 'X64' }
    default { throw "Unexpected target: $target" }
}
$expectedOS = if ($target -eq 'server-x64') { 'Windows Server 2025' } else { 'Windows 11' }
if ($os.Caption -notmatch $expectedOS -or $hostArch -ne $requiredHost) { throw "Wrong OS/architecture for $target" }
$triple, $digest, $env:GOARCH = $drivers[$binary]
Write-Host "OS architecture: $hostArch; CLI and driver: $binary; target: $target"
$root = Join-Path ([IO.Path]::GetTempPath()) ("device-ui-native-" + [guid]::NewGuid().ToString('N'))
New-Item -Type Directory -Path $root | Out-Null
$archive = Join-Path $root 'driver.tgz'
Invoke-WebRequest "https://github.com/vercel-labs/agent-desktop/releases/download/v1.4.0/agent-desktop-v1.4.0-$triple-pc-windows-msvc.tar.gz" -OutFile $archive
if ((Get-FileHash $archive).Hash -ne $digest) { throw 'Unexpected driver digest' }
tar -xzf $archive -C $root
$env:NATIVE_DRIVER = Join-Path $root 'agent-desktop.exe'
$env:NATIVE_CLI = Join-Path $root 'device-ui-mcp.exe'
go build -o $env:NATIVE_CLI ./cmd/device-ui-mcp
& $env:NATIVE_CLI version
$fixture = Join-Path $root ("DeviceUiRecords-" + [guid]::NewGuid().ToString('N').Substring(0,8) + ".exe")
$compiler = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$source = Join-Path $PSScriptRoot 'Records.cs'
$formArch = if ($binary -eq 'X64') { 'x64' } else { 'anycpu' }
& $compiler /nologo /target:winexe "/platform:$formArch" "/out:$fixture" /reference:System.Windows.Forms.dll $source
$form = Start-Process $fixture -PassThru
try {
    $null = $form.WaitForInputIdle(8000)
    $shell = New-Object -ComObject WScript.Shell
    $env:DEVICE_UI_NATIVE = 'desktop'
    $env:NATIVE_APP = [IO.Path]::GetFileName($fixture)
    if ($ManualFocus) {
        Write-Host 'Within 15 seconds, click the title bar of the Device UI MCP Records window. Leave it in front; do not edit the field or click Save.'
        Start-Sleep -Seconds 15
    }
    # Look up the target by our own fixture PID; never select another window.
    for ($i = 0; $i -lt 12; $i++) {
        if ($form.HasExited) { throw "Fixture exited: $($form.ExitCode)" }
        $activated = if (-not $ManualFocus) { $shell.AppActivate([int]$form.Id) } else { 'operator' }
        Start-Sleep -Milliseconds 350
        $windows = & $env:NATIVE_DRIVER list-windows | ConvertFrom-Json
        $match = @($windows.data | Where-Object { $_.pid -eq $form.Id })
        if ($match.Count -eq 1 -and $match[0].app_name) {
            $env:NATIVE_APP = $match[0].app_name
            Write-Host "Fixture listed as $env:NATIVE_APP; focused=$($match[0].is_focused); activation=$activated"
            if ($match[0].is_focused) { break }
            if (-not $ManualFocus -and $i -eq 1) {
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
