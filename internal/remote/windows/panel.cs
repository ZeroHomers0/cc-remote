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
    ClearPage();codes=ids; expires=dates; index=0; hover=-1;
    Text="远程管理 · 已配对设备 ("+codes.Length+")"; Invalidate();
  }
  readonly Panel page=new Panel();
  readonly TextBox address=new TextBox(),secret=new TextBox();
  DateTime deadline,nextCheck,issued;
  Label countdown;
  ProgressBar life;
  PictureBox picture;
  string url;
  int mode=-1;
  bool editing;
  bool first=Environment.GetEnvironmentVariable("CC_PANEL_FIRST")=="true";
  readonly DateTime startup=DateTime.UtcNow;
  public string Address {get{return address.Text;}}
  public string Secret {get{return secret.Text;}}
  void ClearPage(){
    mode=-1;editing=false;page.Hide();secret.Clear();countdown=null;life=null;
    if(picture!=null){picture.Image.Dispose();picture=null;}
    page.Controls.Remove(address);page.Controls.Remove(secret);
    while(page.Controls.Count>0)page.Controls[0].Dispose();
  }
  public void Back(){ClearPage();codes=null;expires=null;hover=-1;Text="CC Remote · 远程管理";Invalidate();}
  protected override void OnVisibleChanged(EventArgs e){
    if(!Visible && (codes!=null||mode!=-1))Back();
    base.OnVisibleChanged(e);
  }
  protected override void WndProc(ref Message m){
    if(m.Msg==0x21&&!editing){m.Result=new IntPtr(3);return;}
    base.WndProc(ref m);
  }
  float scale=1;
  bool dark, online;
  string site;
  readonly string[] labels={"手机扫码配对","已配对设备","连接设置","卸载并清除数据"};
  readonly string[] icons={"\uED14","\uE8EA","\uE713","\uE74D"};
  public event Action<int> Selected;
  protected override bool ShowWithoutActivation { get{return true;} }
  protected override CreateParams CreateParams {get{var cp=base.CreateParams;cp.ExStyle|=0x80;return cp;}}
  public RemotePanel(int host,int pid,string folder,string url){
    owner=host;parent=Process.GetProcessById(pid);dir=folder;site=new Uri(url).Host;
    Text="CC Remote · 远程管理";FormBorderStyle=FormBorderStyle.None;ShowInTaskbar=false;
    StartPosition=FormStartPosition.Manual;TopMost=true;DoubleBuffered=true;AutoScaleMode=AutoScaleMode.None;
    this.url=url;page.Dock=DockStyle.Fill;page.Visible=false;Controls.Add(page);
    KeyPreview=true;KeyDown+=(o,e)=>{if(e.KeyCode==Keys.Escape){e.SuppressKeyPress=true;if(mode!=-1||codes!=null)Back();else Hide();}};
    timer.Interval=180;timer.Tick+=(o,e)=>Follow();timer.Start();
  }
  int S(int n){return (int)Math.Round(n*scale);}
  void LayoutMenu(float dpi){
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
  void Follow(){
    if(parent.HasExited){timer.Stop();Close();Application.ExitThread();return;}
    if((first || Visible) && DateTime.UtcNow>=nextCheck){
    nextCheck=DateTime.UtcNow.AddSeconds(1);
    bool ready=false;
    try{ready=System.IO.File.ReadAllText(System.IO.Path.Combine(dir,"ready.pid")).Trim()==parent.Id.ToString();}catch{}
    if(ready!=online){online=ready;Invalidate();}
    }
    if(first && (DateTime.UtcNow-startup).TotalSeconds>30)first=false;
    if(first && online){
      first=false;LayoutMenu(Math.Max(1f,GetDpiForWindow(Handle)/96f));
      var screen=Screen.FromPoint(Cursor.Position).WorkingArea;
      Location=new Point(screen.Left+(screen.Width-Width)/2,screen.Top+(screen.Height-Height)/2);
      Show();Activate();Execute(0);return;
    }
    if(countdown!=null){
      int seconds=(int)Math.Ceiling((deadline-DateTime.UtcNow).TotalSeconds);
      life.Value=Math.Max(0,Math.Min(300,seconds));
      var file=new System.IO.FileInfo(System.IO.Path.Combine(dir,"pair.png"));
      if(!file.Exists||file.LastWriteTimeUtc!=issued){Notice("二维码已失效","已使用或已作废。可返回查看已配对设备。");}
      else if(seconds<=0){Notice("二维码已过期","请返回并重新生成配对二维码。");}
      else countdown.Text="仅限一次 · "+(seconds/60)+":"+(seconds%60).ToString("00");
    }
    var h=GetForegroundWindow();
    if(h==Handle && Visible)return;
    int id;GetWindowThreadProcessId(h,out id);
    Rect win,region;
    var title=new System.Text.StringBuilder(128);
    if(id!=owner || (GetWindowLong(h,-20)&8)==0 || GetWindowText(h,title,128)==0 || title.ToString()!="CC Switch" ||
       !GetWindowRect(h,out win) || GetWindowRgnBox(h,out region)<2){
      if(Visible)Hide();return;
    }
    float dpi=GetDpiForWindow(h)/96f;
    if(dpi<=0)dpi=1;
    if(!Visible||dpi!=scale)LayoutMenu(dpi);
    var area=Screen.FromHandle(h).WorkingArea;
    int left=win.L+region.L-Width-S(7);
    if(left<area.Left)left=win.L+region.R+S(7);
    if(left+Width>area.Right){Hide();return;}
    int top=Math.Max(area.Top,Math.Min(win.T+region.B-Height,area.Bottom-Height));
    if(Left!=left||Top!=top)Location=new Point(left,top);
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
    if(i==2){Settings();return;}
    if(i>=3){Confirm(i);return;}
    Execute(i);
  }
  void Execute(int action){
    timer.Stop();try{Selected(action);}finally{timer.Start();}
  }
  Color ink {get{return dark?Color.WhiteSmoke:Color.FromArgb(32,32,36);}}
  T Add<T>(T c,int x,int y,int w,int h,string text,int size) where T:Control{
    c.Font=new Font("Microsoft YaHei UI",S(size),FontStyle.Regular,GraphicsUnit.Pixel);
    c.SetBounds(S(x),S(y),S(w),S(h));c.Text=text;c.ForeColor=ink;
    page.Controls.Add(c);return c;
  }
  Button Btn(int x,int y,int w,string caption,Action click){
    var b=Add(new Button(),x,y,w,32,caption,12);
    b.FlatStyle=FlatStyle.Flat;b.FlatAppearance.BorderSize=0;b.Cursor=Cursors.Hand;
    b.BackColor=dark?Color.FromArgb(62,62,66):Color.FromArgb(229,230,234);
    b.Click+=(o,e)=>click();return b;
  }
  void Page(int action,string caption){
    ClearPage();mode=action;hover=-1;Cursor=Cursors.Default;
    Text="远程管理 · "+caption;
    page.BackColor=dark?Color.FromArgb(38,38,42):Color.FromArgb(247,247,249);
    Btn(8,6,54,"‹ 返回",()=>{if(action>=4 && action<=5){ClearPage();Text="远程管理 · 已配对设备 ("+codes.Length+")";Invalidate();}else Back();});
    Add(new Label(),70,6,144,32,caption,13).TextAlign=ContentAlignment.MiddleLeft;
    page.Show();page.BringToFront();
  }
  public void Notice(string title,string msg){
    Page(6,title);Add(new Label(),13,52,190,148,msg,13).TextAlign=ContentAlignment.MiddleCenter;
  }
  public void QR(){
    var path=System.IO.Path.Combine(dir,"pair.png");
    issued=System.IO.File.GetLastWriteTimeUtc(path);
    var qr=new Bitmap(path);
    Page(0,"手机扫码配对");
    picture=Add(new PictureBox(),29,40,158,158,"",11);
    using(qr){picture.Image=new Bitmap(qr);}
    picture.SizeMode=PictureBoxSizeMode.Zoom;
    countdown=Add(new Label(),6,198,204,25,"仅限一次 · 5:00",12);
    life=Add(new ProgressBar(),21,219,174,3,"",10);
    life.Maximum=300;life.Value=300;
    countdown.TextAlign=ContentAlignment.MiddleCenter;deadline=issued.AddMinutes(5);
  }
  void Settings(){
    Page(2,"连接设置");editing=true;
    Add(new Label(),12,45,192,20,"Worker 地址",12);
    Add(address,12,65,192,27,url,13);
    Add(new Label(),12,99,192,20,"连接密钥 · 同地址可留空",12);
    secret.UseSystemPasswordChar=true;
    Add(secret,12,120,192,27,"",13);
    address.BackColor=secret.BackColor=page.BackColor;
    Add(new Label(),12,150,192,24,"保存后会重新连接",11);
    Btn(12,181,192,"保存并重连",()=>Execute(2));
    Activate();address.Focus();address.SelectAll();
  }
  void Confirm(int action){
    string title=action==3?"卸载并清除数据":action==4?"解绑此设备":"全部解绑";
    Page(action,title);
    string msg=action==3?"将恢复快捷方式，删除本机组件、密钥、配对与日志。保留 CC Switch、供应商及云端 Worker。":action==4?"设备 "+DeviceCode+" 将无法再读取或切换供应商。":"所有手机都需重新扫码，现有二维码也会失效。";
    Add(new Label(),13,48,190,95,msg,13).TextAlign=ContentAlignment.MiddleLeft;
    Btn(12,153,192,"确认"+title,()=>Execute(action)).ForeColor=dark?Color.Salmon:Color.Firebrick;
  }
  public void Finish(){
    ClearPage();Hide();timer.Stop();Close();Application.ExitThread();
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
