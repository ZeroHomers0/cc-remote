using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Diagnostics;
using System.Runtime.InteropServices;
using System.Windows.Forms;
using Microsoft.Win32;

public sealed class RemotePanel : Form {
  [StructLayout(LayoutKind.Sequential)] struct Rect { public int L,T,R,B; }
  [DllImport("user32.dll")] static extern IntPtr GetForegroundWindow();
  [DllImport("user32.dll")] static extern uint GetWindowThreadProcessId(IntPtr h,out int id);
  [DllImport("user32.dll")] static extern int GetWindowLong(IntPtr h,int index);
  [DllImport("user32.dll")] static extern bool GetWindowRect(IntPtr h,out Rect rect);
  [DllImport("user32.dll")] static extern int GetWindowRgnBox(IntPtr h,out Rect rect);
  [DllImport("user32.dll",CharSet=CharSet.Unicode)] static extern int GetWindowText(IntPtr h,System.Text.StringBuilder text,int size);
  [DllImport("user32.dll")] static extern bool SetProcessDPIAware();
  [DllImport("user32.dll")] static extern uint GetDpiForWindow(IntPtr h);
  public static void Init(){ SetProcessDPIAware(); Application.EnableVisualStyles(); }
  readonly int owner;
  readonly Process parent;
  readonly Timer timer=new Timer();
  readonly string dir;
  int hover=-1;
  string[] codes,expires;
  int index;
  public string DeviceCode {get{return codes!=null && codes.Length>0 ? codes[index] : "";}}
  public void Devices(string[] ids,string[] dates){
    codes=ids; expires=dates; index=0; hover=-1;
    Text="远程管理 · 已配对设备 ("+codes.Length+")"; Invalidate();
  }
  void Back(){codes=null;expires=null;hover=-1;Text="CC Remote · 远程管理";Invalidate();}
  protected override void OnVisibleChanged(EventArgs e){
    if(!Visible && codes!=null)Back();
    base.OnVisibleChanged(e);
  }
  protected override void WndProc(ref Message m){
    if(m.Msg==0x21){m.Result=new IntPtr(3);return;}
    base.WndProc(ref m);
  }
  float scale=1;
  bool dark, online;
  string site;
  readonly string[] labels={"手机扫码配对","已配对设备","连接设置","卸载并清除数据"};
  readonly string[] icons={"\uED14","\uE8EA","\uE713","\uE74D"};
  public event Action<int> Selected;
  protected override bool ShowWithoutActivation { get{return true;} }
  protected override CreateParams CreateParams {get{var cp=base.CreateParams;cp.ExStyle|=0x08000080;return cp;}}
  public RemotePanel(int host,int pid,string folder,string url){
    owner=host;parent=Process.GetProcessById(pid);dir=folder;site=new Uri(url).Host;
    Text="CC Remote · 远程管理";FormBorderStyle=FormBorderStyle.None;ShowInTaskbar=false;
    StartPosition=FormStartPosition.Manual;TopMost=true;DoubleBuffered=true;AutoScaleMode=AutoScaleMode.None;
    timer.Interval=180;timer.Tick+=(o,e)=>Follow();timer.Start();
  }
  int S(int n){return (int)Math.Round(n*scale);}
  void Follow(){
    if(parent.HasExited){timer.Stop();Close();Application.ExitThread();return;}
    var h=GetForegroundWindow();int id;GetWindowThreadProcessId(h,out id);
    Rect win,region;
    var title=new System.Text.StringBuilder(128);
    if(id!=owner || (GetWindowLong(h,-20)&8)==0 || GetWindowText(h,title,128)==0 || title.ToString()!="CC Switch" ||
       !GetWindowRect(h,out win) || GetWindowRgnBox(h,out region)<2){
      if(Visible)Hide();return;
    }
    float dpi=GetDpiForWindow(h)/96f;
    if(dpi<=0)dpi=1;
    if(!Visible||dpi!=scale){
      scale=dpi;
      dark=Convert.ToInt32(Registry.GetValue(@"HKEY_CURRENT_USER\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize","AppsUseLightTheme",1))==0;
      ClientSize=new Size(S(216),S(228));
      using(var path=new GraphicsPath()){
        int r=S(24);
        path.AddArc(0,0,r,r,180,90);path.AddArc(Width-r,0,r,r,270,90);
        path.AddArc(Width-r,Height-r,r,r,0,90);path.AddArc(0,Height-r,r,r,90,90);path.CloseFigure();
        Region=new Region(path);
      }
      hover=-1;
    }
    var area=Screen.FromHandle(h).WorkingArea;
    int left=win.L+region.L-Width-S(7);
    if(left<area.Left)left=win.L+region.R+S(7);
    if(left+Width>area.Right){Hide();return;}
    int top=Math.Max(area.Top,Math.Min(win.T+region.B-Height,area.Bottom-Height));
    if(Left!=left||Top!=top)Location=new Point(left,top);
    bool ready=false;
    try{ready=System.IO.File.ReadAllText(System.IO.Path.Combine(dir,"ready.pid")).Trim()==parent.Id.ToString();}catch{}
    if(ready!=online){online=ready;Invalidate();}
    if(!Visible)Show();
  }
  int Row(int y){
    if(codes!=null){
      if(y<S(48))return 4;
      if(y<S(103))return -1;
      if(y<S(140))return codes.Length>1?0:-1;
      if(y<S(180)&&codes.Length==0)return -1;
    }
    return y<S(60)||y>=S(220)?-1:(int)((y-S(60))/(40*scale));}
  protected override void OnMouseMove(MouseEventArgs e){int i=Row(e.Y);if(hover!=i){hover=i;Cursor=i<0?Cursors.Default:Cursors.Hand;Invalidate();}}
  protected override void OnMouseLeave(EventArgs e){hover=-1;Invalidate();}
  protected override void OnMouseUp(MouseEventArgs e){
    int i=Row(e.Y);if(e.Button!=MouseButtons.Left||i<0||Selected==null)return;
    if(codes!=null){
      if(i==4){Back();return;}
      if(i==0){index=(index+(e.X<Width/2?codes.Length-1:1))%codes.Length;Invalidate();return;}
      i+=2;
    }
    timer.Stop();if(i!=1&&codes==null)Hide();try{Selected(i);}finally{timer.Start();}
  }
  protected override void OnPaint(PaintEventArgs e){
    var g=e.Graphics;g.SmoothingMode=SmoothingMode.AntiAlias;
    Color fg=dark?Color.WhiteSmoke:Color.FromArgb(32,32,36);
    Color muted=dark?Color.Silver:Color.DimGray;
    Color accent=online?Color.FromArgb(20,166,110):Color.DarkOrange;
    g.Clear(dark?Color.FromArgb(38,38,42):Color.FromArgb(247,247,249));
    using(var head=new Font("Microsoft YaHei UI",S(14),FontStyle.Bold,GraphicsUnit.Pixel))
    using(var body=new Font("Microsoft YaHei UI",S(13),GraphicsUnit.Pixel))
    using(var small=new Font("Microsoft YaHei UI",S(11),GraphicsUnit.Pixel))
    using(var symbol=new Font("Segoe MDL2 Assets",S(16),GraphicsUnit.Pixel))
    using(var dot=new SolidBrush(accent))
    using(var fill=new SolidBrush(dark?Color.FromArgb(63,63,70):Color.FromArgb(226,229,234))){
      var flags=TextFormatFlags.VerticalCenter|TextFormatFlags.SingleLine|TextFormatFlags.EndEllipsis|TextFormatFlags.NoPrefix;
      if(codes!=null){
        var center=flags|TextFormatFlags.HorizontalCenter;
        var red=dark?Color.Salmon:Color.Firebrick;
        TextRenderer.DrawText(g,"‹ 返回",body,new Rectangle(S(8),S(6),S(60),S(34)),fg,flags);
        TextRenderer.DrawText(g,"已配对设备",head,new Rectangle(S(68),S(6),S(134),S(34)),fg,flags);
        g.DrawLine(Pens.Gray,S(13),S(43),S(203),S(43));
        TextRenderer.DrawText(g,codes.Length==0?"暂无已配对设备":"设备 "+DeviceCode,head,new Rectangle(0,S(49),Width,S(28)),fg,center);
        if(codes.Length>0)TextRenderer.DrawText(g,expires[index]+" 到期",small,new Rectangle(0,S(77),Width,S(22)),muted,center);
        if(codes.Length>1)TextRenderer.DrawText(g,"‹ 上一台    "+(index+1)+" / "+codes.Length+"    下一台 ›",body,new Rectangle(0,S(103),Width,S(36)),fg,center);
        for(int i=2;i<=3;i++){
          int y=S(60+40*i);
          if(i==hover)g.FillRectangle(fill,S(6),y,S(204),S(39));
          if(i==2&&codes.Length==0)continue;
          TextRenderer.DrawText(g,i==2?"解绑此设备":"全部解绑并作废二维码",body,new Rectangle(0,y,Width,S(40)),i==2?fg:red,center);
        }
        return;
      }
      TextRenderer.DrawText(g,"远程管理",head,new Rectangle(S(11),S(7),S(110),S(24)),fg,flags);
      g.FillEllipse(dot,S(146),S(16),S(7),S(7));
      TextRenderer.DrawText(g,online?"已连接":"重连中",small,new Rectangle(S(155),S(7),S(58),S(24)),muted,flags);
      TextRenderer.DrawText(g,site,small,new Rectangle(S(12),S(29),S(190),S(20)),muted,flags);
      g.DrawLine(Pens.Gray,S(13),S(55),S(203),S(55));
      for(int i=0;i<4;i++){
        int y=S(60+40*i);
        if(i==hover)g.FillRectangle(fill,S(6),y,S(204),S(39));
        Color c=i==3?(dark?Color.Salmon:Color.Firebrick):fg;
        TextRenderer.DrawText(g,icons[i],symbol,new Rectangle(S(12),y,S(30),S(40)),c,flags);
        TextRenderer.DrawText(g,labels[i],body,new Rectangle(S(43),y,S(155),S(40)),c,flags);
      }
    }
  }
}
