$ErrorActionPreference='Stop'
Add-Type -AssemblyName System.Windows.Forms,System.Drawing
Add-Type -TypeDefinition $env:CC_PANEL_CS -ReferencedAssemblies System.Windows.Forms,System.Drawing
[RemotePanel]::Init()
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
$panel.add_Selected({
  param($index)
  try{
    switch($index){
      0 {
        Invoke-DeviceCommand 'pair'
        $qr=New-Object Windows.Forms.Form
        $qr.Text='手机扫码配对 · 5 分钟内有效，仅限一次'
        $qr.TopMost=$true;$qr.StartPosition='CenterScreen';$qr.ClientSize=New-Object Drawing.Size(420,420)
        $qr.BackgroundImageLayout='Zoom'
        $qr.BackgroundImage=[Drawing.Bitmap]::new([IO.MemoryStream]::new([IO.File]::ReadAllBytes("$dir\pair.png")))
        $timer=New-Object Windows.Forms.Timer;$timer.Interval=300000;$timer.add_Tick({$qr.Close()});$timer.Start()
        [void]$qr.ShowDialog();$timer.Dispose();$qr.BackgroundImage.Dispose();$qr.Dispose()
      }
      1 {Show-Devices}
      2 {Start-Process -FilePath $app -ArgumentList configure -WindowStyle Hidden}
      4 {
        $code=$panel.DeviceCode
        if($code -and [Windows.Forms.MessageBox]::Show($panel,"解绑设备 $code ？该设备将不能再读取或切换供应商。",'解除配对','YesNo','Question','Button2') -eq 'Yes'){Invoke-DeviceCommand "unbind $code";Show-Devices}
      }
      5 {
        if([Windows.Forms.MessageBox]::Show($panel,'所有手机都需要重新扫码。确定继续？','全部解绑','YesNo','Warning','Button2') -eq 'Yes'){Invoke-DeviceCommand 'revoke';Show-Devices}
      }
      3 {Start-Process -FilePath $app -ArgumentList purge -WindowStyle Hidden}
    }
  }catch{[void][Windows.Forms.MessageBox]::Show($_.Exception.Message,'远程管理')}
})
[Windows.Forms.Application]::Run()
