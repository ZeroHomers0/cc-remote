param([switch]$Configure,[switch]$Purge,[switch]$Remove,[string]$SourceExe=$env:CC_SETUP_BINARY)
$ErrorActionPreference='Stop'
if(!$SourceExe){$SourceExe=Join-Path $PSScriptRoot "cc-remote.exe"}
$dir=Join-Path $env:LOCALAPPDATA 'CCRemote'
$agent=Join-Path $dir 'cc-remote.exe'
$links=@("$HOME\Desktop\CC Switch.lnk","$env:APPDATA\Microsoft\Windows\Start Menu\Programs\CC Switch\CC Switch.lnk")
$ws=New-Object -ComObject WScript.Shell
function Stop-Companion {
  Get-Process cc-remote -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq $agent} | ForEach-Object {Stop-Process -Id $_.Id -Force; $_.WaitForExit(3000) | Out-Null}
}
if($Purge){
  Add-Type -AssemblyName System.Windows.Forms
  if([Windows.Forms.MessageBox]::Show('将停止 CC Remote，恢复快捷方式，清除本机所有配对、连接密钥和日志。不会删除 CC Switch、供应商或云端 Worker。','卸载并清除本机数据','YesNo','Warning','Button2') -ne 'Yes'){return}
  if([IO.Path]::GetFullPath($SourceExe) -eq $agent -and !$env:CC_SETUP_BINARY){throw '请从下载目录运行卸载'}
  $Remove=$true
}
if($Remove){
  if(!(Test-Path -LiteralPath $dir)){return}
  if((Get-Item -LiteralPath $dir -Force).Attributes -band [IO.FileAttributes]::ReparsePoint){throw '无法清理重定向目录'}
  for($i=0;$i -lt $links.Count;$i++){
    if((Test-Path $links[$i]) -and $ws.CreateShortcut($links[$i]).TargetPath -eq $agent -and !(Test-Path "$dir\original-$i.lnk")){throw '缺少原始快捷方式备份，请先恢复 CC Switch 快捷方式'}
  }
  for($i=0;$i -lt $links.Count;$i++){
    if((Test-Path "$dir\original-$i.lnk") -and $ws.CreateShortcut($links[$i]).TargetPath -eq $agent){
      Copy-Item -LiteralPath "$dir\original-$i.lnk" -Destination $links[$i] -Force
    }
  }
  Stop-Companion
  if($Purge){
    foreach($file in @('devices-v2.db','devices-v2.db-wal','devices-v2.db-shm','devices-v2.db-journal','worker.json','pair.png','ready.pid','status.log','original-0.lnk','original-1.lnk','cc-remote.exe','cc-remote.new.exe')){
      $item=Join-Path $dir $file
      if(Test-Path -LiteralPath $item -PathType Leaf){Remove-Item -LiteralPath $item -Force}
    }
    if(!(Get-ChildItem -LiteralPath $dir -Force)){[IO.Directory]::Delete($dir,$false)}
    [void][Windows.Forms.MessageBox]::Show('CC Remote 已卸载。本机配对已失效，请在手机上清除站点数据。','CC Remote')
  }elseif(Test-Path $agent){Start-Process -FilePath $agent -ArgumentList 'revoke' -WindowStyle Hidden -Wait}
  return
}
if(!$Configure -and (Test-Path "$dir\worker.json") -and $env:CC_SETUP_BINARY){
  Add-Type -AssemblyName System.Windows.Forms,System.Drawing
  $menu=New-Object Windows.Forms.Form
  $menu.Text='CC Remote · 已安装'
  $menu.ClientSize=New-Object Drawing.Size(350,150)
  $menu.StartPosition='CenterScreen'
  $menu.FormBorderStyle='FixedDialog'
  $menu.MaximizeBox=$false
  foreach($option in @(@('重新配置连接',16,'OK'),@('卸载并清除本机数据',80,'No'))){
    $btn=New-Object Windows.Forms.Button
    $btn.Text=$option[0];$btn.SetBounds(18,$option[1],314,50)
    $btn.DialogResult=$option[2];$menu.Controls.Add($btn)
  }
  $choice=$menu.ShowDialog()
  if($choice -eq 'No'){Start-Process -FilePath $SourceExe -ArgumentList 'purge' -WindowStyle Hidden;return}
  if($choice -ne 'OK'){return}
}
$hosts=@(Get-Process cc-switch -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Path -Unique)
if($hosts.Count -ne 1 -or !$hosts[0]){throw 'Start CC Switch first.'}
$hostExe=$hosts[0]
$usable=@($links | Where-Object {(Test-Path $_) -and ($ws.CreateShortcut($_).TargetPath -in @($hostExe,$agent)) -and (!$ws.CreateShortcut($_).Arguments -or $ws.CreateShortcut($_).Arguments -eq 'launch')})
if(!$usable.Count){throw 'Create a CC Switch.lnk on your desktop pointing to cc-switch.exe first.'}
New-Item -ItemType Directory -Path $dir -Force | Out-Null

Add-Type -AssemblyName System.Windows.Forms,System.Drawing,System.Security
[Windows.Forms.Application]::EnableVisualStyles()
$form=New-Object Windows.Forms.Form
$form.Text='CC Remote · 连接电脑'
$form.ClientSize=New-Object Drawing.Size(465,255)
$form.StartPosition='CenterScreen'
$form.FormBorderStyle='FixedDialog'
$form.MaximizeBox=$false
$form.Font=New-Object Drawing.Font('Microsoft YaHei UI',10)
function Add-Field($caption,$top,$private){
 $label=New-Object Windows.Forms.Label
 $label.Text=$caption;$label.SetBounds(20,$top,425,26);$form.Controls.Add($label)
 $field=New-Object Windows.Forms.TextBox
 $field.SetBounds(20,($top+28),425,32);$field.UseSystemPasswordChar=$private
 $form.Controls.Add($field)
 return $field
}
$address=Add-Field '你部署的 Worker 地址（https://…）' 14 $false
$credential=Add-Field '连接密钥 RELAY_SECRET（不是 Cloudflare API 令牌）' 87 $true
$old=$null
if(Test-Path "$dir\worker.json"){
  $old=Get-Content -LiteralPath "$dir\worker.json" -Raw -Encoding UTF8|ConvertFrom-Json
  $address.Text=$old.URL
  $form.Text='连接设置 · 地址不变时密钥可留空'
}
$submit=New-Object Windows.Forms.Button
$submit.Text='连接并生成配对码';$submit.SetBounds(20,185,425,46)
$submit.DialogResult='OK';$form.AcceptButton=$submit;$form.Controls.Add($submit)
if($form.ShowDialog() -ne 'OK'){return}
$url=$address.Text.Trim().TrimEnd('/').ToLowerInvariant()
$key=$credential.Text.Trim()
if(!$key -and $old -and $old.URL -ceq $url){
 $key=[Text.Encoding]::UTF8.GetString([Security.Cryptography.ProtectedData]::Unprotect([Convert]::FromBase64String($old.Protected),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser))
}
if($url -notmatch '^https://[a-z0-9.-]+\.[a-z]{2,}$' -or $key -notmatch '^[!-~]{32,128}$' -or $key -match '^cf[au]t_'){throw '请检查 Worker 网址和连接密钥。密钥应为 32 至 128 个无空格 ASCII 字符。'}
$blob=[Security.Cryptography.ProtectedData]::Protect([Text.Encoding]::UTF8.GetBytes($key),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser)
$cfg=@{URL=$url;Host=$hostExe;Protected=[Convert]::ToBase64String($blob)}
Copy-Item -LiteralPath $SourceExe -Destination "$dir\cc-remote.new.exe" -Force
Stop-Companion
if($SourceExe -ne $agent){Move-Item -LiteralPath "$dir\cc-remote.new.exe" -Destination $agent -Force}
else{Remove-Item -LiteralPath "$dir\cc-remote.new.exe"}
[IO.File]::WriteAllText("$dir\worker.json",($cfg|ConvertTo-Json))
for($i=0;$i -lt $links.Count;$i++){
  if($links[$i] -notin $usable){continue}
  $link=$ws.CreateShortcut($links[$i])
  if($link.TargetPath -eq $agent){continue}
  Copy-Item -LiteralPath $links[$i] -Destination "$dir\original-$i.lnk" -Force
  $link.TargetPath=$agent
  $link.Arguments='launch'
  $link.IconLocation="$hostExe,0"
  $link.Save()
}
$ready=Join-Path $dir 'ready.pid'
$running=Start-Process -FilePath $agent -ArgumentList 'run' -PassThru -WindowStyle Hidden
for($i=0;$i -lt 60;$i++){
 Start-Sleep -Milliseconds 500
 if($running.HasExited){break}
 if((Test-Path $ready) -and (Get-Content $ready -Raw) -eq [string]$running.Id){
  $pair=Start-Process -FilePath $agent -ArgumentList 'pair' -PassThru -Wait -WindowStyle Hidden
  if($pair.ExitCode){throw '无法生成配对码'}
  Start-Process -FilePath "$dir\pair.png"
  return
 }
}
throw '连接未成功。请检查 Worker 地址、密钥和网络，再运行安装程序。'
