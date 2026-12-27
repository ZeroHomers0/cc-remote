$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
$request=([Console]::In.ReadToEnd() | ConvertFrom-Json)
Add-Type -AssemblyName UIAutomationClient,UIAutomationTypes
$A=[System.Windows.Automation.AutomationElement]
$scope=[System.Windows.Automation.TreeScope]::Descendants
function Nodes { $root.FindAll($scope,[System.Windows.Automation.Condition]::TrueCondition) }
function Press($node) { $node.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke() }
function Find-Window {
  $proc=Get-Process -Id $request.pid
  if ($proc.ProcessName -ne 'cc-switch') {throw 'closed'}

  Add-Type 'using System; using System.Runtime.InteropServices; public class CCWindows {
    [DllImport("user32.dll")]static extern bool EnumWindows(Callback cb, IntPtr arg);
    [DllImport("user32.dll")]static extern int GetWindowLong(IntPtr h,int index);
    [DllImport("user32.dll",CharSet=CharSet.Unicode)]static extern int GetWindowText(IntPtr h,System.Text.StringBuilder s,int size);
    public static IntPtr MainWindow(uint pid){
      IntPtr found=IntPtr.Zero;
      EnumWindows(delegate(IntPtr h,IntPtr arg){
        uint id;GetWindowThreadProcessId(h,out id);
        if(id!=pid)return true;
        var title=new System.Text.StringBuilder(128);GetWindowText(h,title,128);
        if(title.ToString()!="CC Switch" || (GetWindowLong(h,-20)&8)!=0)return true;
        found=h;return false;
      },IntPtr.Zero);return found;
    }
    public delegate bool Callback(IntPtr h,IntPtr l);
    [DllImport("user32.dll")]static extern bool EnumChildWindows(IntPtr h,Callback proc,IntPtr l);
    [DllImport("user32.dll")]static extern int GetClassName(IntPtr h,System.Text.StringBuilder s,int n);
    public static IntPtr Web(IntPtr main){
      IntPtr found=IntPtr.Zero;
      EnumChildWindows(main, delegate(IntPtr h,IntPtr l){
        var cls=new System.Text.StringBuilder(256);
        GetClassName(h,cls,256);
        if(cls.ToString()!="Chrome_WidgetWin_1")return true;
        found=h;return false;
      },IntPtr.Zero);
      return found==IntPtr.Zero ? main : found;
    }
    [DllImport("user32.dll",CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string cls,string title);
    [DllImport("user32.dll")] public static extern uint GetWindowThreadProcessId(IntPtr h,out uint id);
  }'
  $h=[CCWindows]::MainWindow($proc.Id)
  [uint32]$owner=0
  [void][CCWindows]::GetWindowThreadProcessId($h,[ref]$owner)
  if($owner -ne $proc.Id){throw 'hidden'}
  return $A::FromHandle([CCWindows]::Web($h))
}
$root=Find-Window
$nodes=Nodes
$labels=@($request.labels)
function OnPage { return @($nodes|Where-Object {$_.Current.Name -in $headers}).Count -eq 1 }
$headers=@($labels|ForEach-Object {"$_ 的更多操作"})
if(!(OnPage)){
  $tab=@($nodes|Where-Object {$_.Current.Name -in $labels -and $_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Button})
  if($tab.Count -ne 1){throw 'tab'}
  Press $tab[0]
  Start-Sleep -Milliseconds 750
  $nodes=Nodes
}
if(!(OnPage)){throw 'wrong page'}
$names=@($nodes|ForEach-Object {$_.Current.Name})
$starts=@(for($i=0;$i -lt $names.Count;$i++){if($names[$i] -eq '拖拽排序'){$i}})+@($names.Count)
$forceDirect=$request.action -ceq '仍然直连切换'
$requiredAction=$request.action
if($forceDirect){
  if($labels -contains 'Claude Desktop'){throw 'direct unavailable'}
  $requiredAction='开启路由'
}
$cards=@()
$buttons=@()
for($j=0;$j -lt $starts.Count-1;$j++){
  $start=$starts[$j]+1
  $end=$starts[$j+1]-1
  if($end -lt $start){continue}
  $slice=$names[$start..$end]
  $name=$slice[0]
  if($slice -notcontains "编辑 $name"){continue}
  # ProviderCard / QuotaLines expose merged rows as one accessible button.
  $badges=@()
  $lines=@()
  $plan=''
  for($k=$start+1;$k -le $end;$k++){
    $text=$names[$k]
    if(!$text -or $text -ceq $name){continue}
    $kind=$nodes[$k].Current.ControlType
    if($kind -eq [System.Windows.Automation.ControlType]::Text){
      if($text -match '^(官方|直连时使用|切换后默认|默认|没有模型|\d+ 个模型|Hermes 托管|协议不同|P\d+|OpenAI 账号)$'){$badges+=$text;continue}
      if($text -match '^(Plus|Pro|Pro\+|Free|Team|Business|Enterprise|Edu|Max(?: (?:5|20)x)?|Ultra|Go|Individual|Premium|Starter)$'){$plan=$text;continue}
    }elseif($kind -ne [System.Windows.Automation.ControlType]::Button){continue}
    if($text -match '^(?:编辑 |用 |删除 |复制 |打开 |https?://)' -or $text -match '的更多操作$'){continue}
    if($text -match '^(?:套餐已过期|登录已过期|令牌待刷新|额度查询失败|点刷新查询额度|余额 |Key 剩余 |剩余额度 |已用 |Credits 约 |重置剩余 |已用完|已过期|已到期|已失效|授权已过期|查询失败|未查到|暂无额度)' -or
       $text -match '^[\p{L}\d ._+()/\-]{0,36}(?:(?:剩余|已用)\s*\d+(?:\.\d+)?%|已用完| \d+(?:\.\d+)?%(?:\s|$))'){
      $lines+=$text
    }
  }
  $quota=($lines|Select-Object -Unique) -join "`n"
  $status=''
  $action=''
  foreach($text in @('使用中','路由中','当前默认')){if($slice -contains $text){$status=$text}}
  for($k=$start+1;$k -le $end;$k++){
    if($nodes[$k].Current.ControlType -ne [System.Windows.Automation.ControlType]::Button){continue}
    if($names[$k] -in @('移除','停用') -and !$status){$status='已启用'}
    if($names[$k] -in @('切换','路由到此','回到直连并使用','添加','启用','设为默认') -and $nodes[$k].Current.IsEnabled){
      if($action){throw 'duplicate actions'}
      $action=$names[$k]
      if($action -eq '切换' -and $slice -contains '需要路由'){$action='开启路由'}
      if($request.target -and $name -ceq $request.target -and $requiredAction -ceq $action){$buttons+=$nodes[$k]}
    }
  }
  $cards+=@{badges=@($badges|Select-Object -Unique);name=$name;current=[bool]$status;status=$status;action=$action;quota=[string]$quota;plan=[string]$plan;route=($slice -contains '需要路由')}
}
if($request.target){
  if($buttons.Count -ne 1 -or @($cards|Where-Object {$_.name -ceq $request.target}).Count -ne 1){throw 'ambiguous'}
  $now=@($cards|Where-Object current|ForEach-Object name|Sort-Object)
  $before=@($request.expected|Sort-Object)
  if($before.Count -ne $now.Count){throw 'stale'}
  for($j=0;$j -lt $now.Count;$j++){if($before[$j] -cne $now[$j]){throw 'changed'}}
  if($nodes|Where-Object {$_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Window}){throw 'existing dialog'}
  Press $buttons[0]
  if($requiredAction -in @('开启路由','回到直连并使用')){
    $title="$($request.target) 需要路由"
    $confirm='开始路由并使用它'
    $route=$requiredAction -eq '开启路由'
    if($forceDirect){$confirm='仍然直连切换'}
    if(!$route){$confirm='回到直连'}
    for($attempt=0;$attempt -lt 12;$attempt++){
      Start-Sleep -Milliseconds 160
      $all=Nodes
      $dialogs=@($all|Where-Object {$_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Window})
      if($dialogs.Count -eq 1){break}
    }
    if($dialogs.Count -ne 1){throw 'missing dialog'}
    $dlg=$dialogs[0]
    $inside=$dlg.FindAll($scope,[System.Windows.Automation.Condition]::TrueCondition)
    $texts=@($inside|ForEach-Object {$_.Current.Name})
    $matched=$false
    foreach($app in $labels){
      if($route){
        if($dlg.Current.Name -ceq $title -and ($texts|Where-Object {$_.StartsWith("$($request.target)：") -and $_.EndsWith("直连切换过去，$app 会无法使用它。")})){$matched=$true}
      }elseif($dlg.Current.Name -cin @("把 $app 从「路由」切回直连？","把 $app 从「聚合」切回直连？") -and $texts -ccontains "$app 会直接连接 $($request.target)，请求不再经过 CC Switch。"){
        $matched=$true
      }
    }
    if(!$matched){throw 'unexpected dialog'}
    $chosen=@($inside|Where-Object {$_.Current.Name -ceq $confirm -and $_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Button -and $_.Current.IsEnabled})
    if($chosen.Count -ne 1){throw 'confirm unavailable'}
    Press $chosen[0]
  }
}
ConvertTo-Json -InputObject $cards -Compress
