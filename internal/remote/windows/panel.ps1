$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
Add-Type -TypeDefinition $env:CC_PANEL_CS -ReferencedAssemblies System.Windows.Forms,System.Drawing
[RemotePanel]::Init()
$cleanup=[ScriptBlock]::Create($env:CC_PANEL_INSTALL)
Remove-Item Env:CC_PANEL_CS,Env:CC_PANEL_INSTALL
Add-Type -AssemblyName System.Security
$dir=Join-Path $env:LOCALAPPDATA 'CCRemote'
$app=Join-Path $dir 'cc-remote.exe'
$panel=[RemotePanel]::new([int]$env:CC_PANEL_HOST,[int]$env:CC_PANEL_PID,$dir,$env:CC_PANEL_URL)
function Invoke-DeviceCommand($operation){
  $p=Start-Process -FilePath $app -ArgumentList $operation -WindowStyle Hidden -PassThru -Wait
  if($p.ExitCode){throw '操作失败，请检查连接状态和本机日志。'}
}
function Show-Devices {
  $json=& $app devices | Out-String
  if($LASTEXITCODE -or !$json.Trim()){throw '无法读取配对设备。'}
  $items=@(ConvertFrom-Json -InputObject $json | ForEach-Object {foreach($device in $_){$device}})
  $panel.Devices([string[]]@($items|ForEach-Object {$_.Code}),[string[]]@($items|ForEach-Object {$_.Expires}))
}
function Save-Connection {
  $file=Join-Path $dir 'worker.json'
  $cfg=Get-Content -LiteralPath $file -Raw -Encoding UTF8|ConvertFrom-Json
  $url=$panel.Address.Trim().TrimEnd('/').ToLowerInvariant()
  $key=$panel.Secret.Trim()
  if($url -notmatch '^https://[a-z0-9.-]+\.[a-z]{2,}$'){throw '请填写有效的 HTTPS 地址。'}
  if(!$key -and $url -cne $cfg.URL){throw '更改地址时请填写新地址的连接密钥。'}
  if($key){
    if($key -notmatch '^[!-~]{32,128}$' -or $key -match '^cf[au]t_'){throw '请填写 32 至 128 位 RELAY_SECRET，不能使用 API 令牌。'}
    $blob=[Security.Cryptography.ProtectedData]::Protect([Text.Encoding]::UTF8.GetBytes($key),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser)
    $cfg.Protected=[Convert]::ToBase64String($blob)
  }
  $cfg.URL=$url
  $hostProcess=Get-Process -Id ([int]$env:CC_PANEL_PID)
  if($hostProcess.Path -ne $app){throw '后台进程已变化，请重新打开菜单。'}
  $tmp=Join-Path $dir ([IO.Path]::GetRandomFileName())
  try{
    [IO.File]::WriteAllText($tmp,($cfg|ConvertTo-Json))
    [IO.File]::Replace($tmp,$file,[System.Management.Automation.Language.NullString]::Value)
  }finally{if(Test-Path -LiteralPath $tmp){Remove-Item -LiteralPath $tmp}}
  $hostProcess.Kill()
  if(!$hostProcess.WaitForExit(5000)){throw '请重新启动 CC Switch。'}
  Start-Process -FilePath $app -ArgumentList run -WindowStyle Hidden
  $panel.Finish()
}
$panel.add_Selected({
  param($index)
  try{
    switch($index){
      0 {Invoke-DeviceCommand 'pair';$panel.QR()}
      1 {Show-Devices}
      2 {Save-Connection}
      3 {& $cleanup -Purge -Inline -SourceExe $app;$panel.Finish()}
      4 {if($panel.DeviceCode){Invoke-DeviceCommand "unbind $($panel.DeviceCode)";Show-Devices}}
      5 {Invoke-DeviceCommand 'revoke';Show-Devices}
    }
  }catch{$panel.Notice('操作未完成',$_.Exception.Message)}
})
[Windows.Forms.Application]::Run()
