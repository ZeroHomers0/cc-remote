param([switch]$Remove,[string]$SourceExe=$env:CC_SETUP_BINARY)
$ErrorActionPreference='Stop'
if(!$SourceExe){$SourceExe=Join-Path $PSScriptRoot "cc-remote.exe"}
$dir=Join-Path $env:LOCALAPPDATA 'CCRemote'
$agent=Join-Path $dir 'cc-remote.exe'
$links=@("$HOME\Desktop\CC Switch.lnk","$env:APPDATA\Microsoft\Windows\Start Menu\Programs\CC Switch\CC Switch.lnk")
$ws=New-Object -ComObject WScript.Shell
function Stop-Companion {
  Get-Process cc-remote -ErrorAction SilentlyContinue | Where-Object {$_.Path -eq $agent} | ForEach-Object {Stop-Process -Id $_.Id -Force; $_.WaitForExit(3000) | Out-Null}
}
if($Remove){
  for($i=0;$i -lt $links.Count;$i++){
    if((Test-Path "$dir\original-$i.lnk") -and $ws.CreateShortcut($links[$i]).TargetPath -eq $agent){
      Copy-Item -LiteralPath "$dir\original-$i.lnk" -Destination $links[$i] -Force
    }
  }
  if(Test-Path $agent){Start-Process -FilePath $agent -ArgumentList 'revoke' -WindowStyle Hidden -Wait}
  Stop-Companion
  return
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
$submit=New-Object Windows.Forms.Button
$submit.Text='连接并生成配对码';$submit.SetBounds(20,185,425,46)
$submit.DialogResult='OK';$form.AcceptButton=$submit;$form.Controls.Add($submit)
if($form.ShowDialog() -ne 'OK'){return}
$url=$address.Text.Trim().TrimEnd('/').ToLowerInvariant()
$key=$credential.Text.Trim()
if($url -notmatch '^https://[a-z0-9.-]+\.[a-z]{2,}$' -or $key -notmatch '^[!-~]{32,128}$' -or $key -match '^cf[au]t_'){throw '请检查 Worker 网址和连接密钥。密钥应为 32 至 128 个无空格 ASCII 字符。'}
$blob=[Security.Cryptography.ProtectedData]::Protect([Text.Encoding]::UTF8.GetBytes($key),$null,[Security.Cryptography.DataProtectionScope]::CurrentUser)
$cfg=@{URL=$url;Host=$hostExe;Protected=[Convert]::ToBase64String($blob)}
Copy-Item -LiteralPath $SourceExe -Destination "$dir\cc-remote.new.exe" -Force
Stop-Companion
Move-Item -LiteralPath "$dir\cc-remote.new.exe" -Destination $agent -Force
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
