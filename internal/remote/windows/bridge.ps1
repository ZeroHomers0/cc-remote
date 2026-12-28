param($request)
$ErrorActionPreference='Stop'
[Console]::OutputEncoding=[Text.UTF8Encoding]::new($false)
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
function Read-Tabs {
  $tabs=@{}
  $active='';$viewed=''
  foreach($node in $nodes){
    $caption=$node.Current.Name
    if($caption -eq '拖拽排序'){break}
    if($caption -notmatch '^(直连|路由|聚合)\s*(生效中)?$' -or $node.Current.ControlType -ne [System.Windows.Automation.ControlType]::Button){continue}
    $key=$Matches[1]
    $toggle=$node.GetCurrentPattern([System.Windows.Automation.TogglePattern]::Pattern)
    if($Matches[2]){$active=$key}
    if($toggle.Current.ToggleState -eq 'On'){$viewed=$key}
    $tabs[$key]=$toggle
  }
  return @{tabs=$tabs;active=$active;view=$viewed}
}
$state=Read-Tabs
if($request.target){
  if($state.active -cne [string]$request.mode -or $state.view -cne [string]$request.view){throw 'mode changed'}
}elseif($request.view -and $request.view -ne 'check' -and $state.view -ne $request.view){
  if(!$state.tabs.ContainsKey($request.view)){throw 'unknown tab'}
  $state.tabs[$request.view].Toggle()
  for($retry=0;$retry -lt 12;$retry++){
    Start-Sleep -Milliseconds 45
    $nodes=Nodes
    $state=Read-Tabs
    if($state.view -eq $request.view){break}
  }
  if(!(OnPage) -or $state.view -ne $request.view){throw 'view changed'}
}
$mode=$state.active;$view=$state.view
$modes=@('直连','路由','聚合'|Where-Object {$state.tabs.ContainsKey($_)})
$enter=''
if($mode -and $view -ne $mode){
  if($view -eq '路由'){$enter='开始路由'}
  if($view -eq '聚合'){$enter='切换到聚合模式'}
}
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
  if($enter){
    $action=$enter;$status=''
    if($names -cnotcontains $enter){$action=''}
  }
  $cards+=@{view=$view;modes=$modes;mode=$mode;badges=@($badges|Select-Object -Unique);name=$name;current=[bool]$status;status=$status;action=$action;quota=[string]$quota;plan=[string]$plan;route=($slice -contains '需要路由')}
}
function Find-ModeDialog {
  for($retry=0;$retry -lt 10;$retry++){
    $dialogs=@($root.FindAll($scope,[System.Windows.Automation.PropertyCondition]::new($A::ControlTypeProperty,[System.Windows.Automation.ControlType]::Window)))
    if($dialogs.Count){break}
    Start-Sleep -Milliseconds 150
  }
  if($dialogs.Count -ne 1){throw 'missing mode dialog'}
  $app=$labels[0]
  $title=if($mode -eq '直连'){"让 $app 使用$($view)模式？"}else{"把 $app 从「$mode」切换到「$view」？"}
  if($dialogs[0].Current.Name -cne $title){throw 'unexpected mode dialog'}
  $dialogs[0].FindAll($scope,[System.Windows.Automation.Condition]::TrueCondition)
}
function Invoke-ModeButton($caption){
  $choice=@(Find-ModeDialog|Where-Object {$_.Current.Name -ceq $caption -and $_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Button -and $_.Current.IsEnabled})
  if($choice.Count -ne 1){throw 'missing mode button'}
  Press $choice[0]
}
function Find-Picker {
  $caption=if($view -eq '路由'){'路由到'}else{'默认供应商'}
  $picks=@(Find-ModeDialog|Where-Object {$_.Current.Name -ceq $caption -and $_.Current.ControlType -eq [System.Windows.Automation.ControlType]::ComboBox})
  if($picks.Count -ne 1){throw 'missing picker'}
  return $picks[0]
}
if($enter -and $request.target){
  if($request.target -and ($request.action -cne $enter -or @($cards|Where-Object {$_.name -ceq $request.target}).Count -ne 1)){throw 'stale target'}
  $cta=@($nodes|Where-Object {$_.Current.Name -ceq $enter -and $_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Button -and $_.Current.IsEnabled})
  if($cta.Count -ne 1 -or ($nodes|Where-Object {$_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Window})){throw 'missing activation'}
  Press $cta[0]
  Start-Sleep -Milliseconds 400
  $submitted=$false
  try{
    $pick=Find-Picker
    $pick.GetCurrentPattern([System.Windows.Automation.ExpandCollapsePattern]::Pattern).Expand()
    Start-Sleep -Milliseconds 350
    $options=@($root.FindAll($scope,[System.Windows.Automation.PropertyCondition]::new($A::ControlTypeProperty,[System.Windows.Automation.ControlType]::ListItem))|Where-Object {$_.Current.IsEnabled -and $_.GetSupportedPatterns().ProgrammaticName -contains 'SelectionItemPatternIdentifiers.Pattern'})
    if(!$options.Count){throw 'missing options'}
    $chosen=$null
    foreach($card in $cards){
      $hits=@($options|Where-Object {$_.Current.Name -ceq $card.name -or ($card.badges -contains '官方' -and $_.Current.Name -ceq "$($card.name)（官方）")})
      if($hits.Count -ne 1){$card.action='';continue}
      $candidate=$hits[0].Current.Name
      if(@($cards|Where-Object {$_.name -ceq $candidate -or ($_.badges -contains '官方' -and "$($_.name)（官方）" -ceq $candidate)}).Count -ne 1){$card.action='';continue}
      if($request.target -ceq $card.name){$chosen=$hits[0]}
    }
    $option=if($chosen){$chosen}else{$options[0]}
    $value=$option.Current.Name
    $option.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern).Select()
    Start-Sleep -Milliseconds 400
    if($request.target){
      if(!$chosen -or (Find-Picker).GetCurrentPattern([System.Windows.Automation.ValuePattern]::Pattern).Current.Value -cne $value){throw 'wrong selection'}
      Invoke-ModeButton $enter
      $submitted=$true
    }
  }finally{
    if(!$submitted){Invoke-ModeButton '取消';Start-Sleep -Milliseconds 220}
  }
}elseif($request.target){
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
