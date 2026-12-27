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
    public static IntPtr MainWindow(){return FindWindow(null,"CC Switch");}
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
  $h=[CCWindows]::MainWindow()
  [uint32]$owner=0
  [void][CCWindows]::GetWindowThreadProcessId($h,[ref]$owner)
  if($owner -ne $proc.Id){throw 'hidden'}
  return $A::FromHandle([CCWindows]::Web($h))
}
$root=Find-Window
$nodes=Nodes
if(!($nodes | Where-Object {$_.Current.Name -eq 'Codex 的更多操作'})){
  $tab=@($nodes | Where-Object {$_.Current.Name -eq 'Codex' -and $_.Current.ControlType -eq [System.Windows.Automation.ControlType]::Button})
  if($tab.Count -ne 1){throw 'tab'}
  Press $tab[0]
  Start-Sleep -Milliseconds 650
  $nodes=Nodes
}
$names=@($nodes | ForEach-Object {$_.Current.Name})
if($names -notcontains 'Codex 的更多操作' -or $names -notcontains '直连 生效中'){throw 'direct'}
$starts=@(for($i=0;$i -lt $names.Count;$i++){if($names[$i] -eq '拖拽排序'){$i}})+@($names.Count)
$cards=@()
$buttons=@()
for($j=0;$j -lt $starts.Count-1;$j++){
  $start=$starts[$j]+1
  $end=$starts[$j+1]-1
  $slice=$names[$start..$end]
  $name=$slice[0]
  if($slice -notcontains '官方' -or $slice -notcontains "编辑 $name"){continue}
  $quota=($slice | Where-Object {$_ -match '小时剩余|每周剩余'} | Select-Object -First 1)
  $plan=($slice | Where-Object {$_ -match '^(Plus|Pro|Free|Team|Business|Enterprise|Edu)$'} | Select-Object -First 1)
  $cards+=@{name=$name;current=($slice -contains '使用中');quota=[string]$quota;plan=[string]$plan}
  if($name -ceq $request.target -and $request.target){
    for($k=$start;$k -le $end;$k++){
      if($names[$k] -eq '切换' -and $nodes[$k].Current.ControlType -eq [System.Windows.Automation.ControlType]::Button){$buttons+=$nodes[$k]}
    }
  }
}
if($request.target){
  if($buttons.Count -ne 1 -or @($cards | Where-Object {$_.name -ceq $request.target}).Count -ne 1){throw 'ambiguous'}
  if(@($cards | Where-Object {$_.current -and $_.name -ceq $request.expected}).Count -ne 1){throw 'stale'}
  Press $buttons[0]
}
ConvertTo-Json -InputObject $cards -Compress
