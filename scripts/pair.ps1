$ErrorActionPreference='Stop'
$dir=Join-Path $env:LOCALAPPDATA 'CCRemote'
if(!(Get-Process cc-remote -ErrorAction SilentlyContinue)){throw '请先从桌面或开始菜单打开 CC Switch'}
$p=Start-Process -FilePath "$dir\cc-remote.exe" -ArgumentList 'pair' -WindowStyle Hidden -PassThru -Wait
if($p.ExitCode){throw '尚未配置 Workers，无法生成配对码'}
Start-Process -FilePath "$dir\pair.png"
