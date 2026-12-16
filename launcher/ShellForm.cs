using System;
using System.Drawing;
using System.IO;
using System.Runtime.InteropServices;
using System.Threading.Tasks;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

internal sealed class ShellForm : Form
{
    private const int WM_NCHITTEST = 0x0084;
    private const int WM_GETMINMAXINFO = 0x0024;
    private const int WM_NCCALCSIZE = 0x0083;
    private const int HTLEFT = 10, HTRIGHT = 11, HTTOP = 12, HTTOPLEFT = 13, HTTOPRIGHT = 14;
    private const int HTBOTTOM = 15, HTBOTTOMLEFT = 16, HTBOTTOMRIGHT = 17, HTCAPTION = 2;
    private const int RESIZE_EDGE = 6;

    private readonly string _appUrl;
    private WebView2 _view;
    private bool _light = true;
    private bool _fullscreen;
    private Rectangle _restoreBounds;
    private Rectangle _normalBounds;
    private FormWindowState _lastState = FormWindowState.Normal;
    private bool _restoring;
    private bool _pendingRestore;

    public ShellForm(string appUrl)
    {
        _appUrl = appUrl;
            Text = "ThesisLoom · 论文写作 Agent 工作台";
        FormBorderStyle = FormBorderStyle.None;
        StartPosition = FormStartPosition.Manual;
        BackColor = Color.FromArgb(0xF5, 0xF5, 0xF4);
        MinimumSize = new Size(980, 660);
        KeyPreview = true;
        try { Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath); } catch { }

        var area = Screen.PrimaryScreen.WorkingArea;
        int w = Math.Min(1640, Math.Max(1120, (int)(area.Width * 0.88)));
        int h = Math.Min(1040, Math.Max(740, (int)(area.Height * 0.90)));
        Bounds = new Rectangle(area.X + (area.Width - w) / 2, area.Y + (area.Height - h) / 2, w, h);

        _view = new WebView2 { Dock = DockStyle.Fill };
        Controls.Add(_view);

        Load += async (s, e) => await InitAsync();
        Shown += (s, e) =>
        {
            ApplyFramePolish();
            _normalBounds = Bounds;
        };
        Resize += (s, e) => PostMaximizedState();
    }

    private async Task InitAsync()
    {
        try
        {
            string dataDir = Path.Combine(
                Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
                "ThesisLoom", "WebView2");
            Directory.CreateDirectory(dataDir);

            var env = await CoreWebView2Environment.CreateAsync(null, dataDir, null);
            await _view.EnsureCoreWebView2Async(env);

            var core = _view.CoreWebView2;
            core.Settings.AreDefaultContextMenusEnabled = true;
            core.Settings.IsStatusBarEnabled = false;
            core.Settings.AreDevToolsEnabled = true;
            core.Settings.IsZoomControlEnabled = false;

            await core.AddScriptToExecuteOnDocumentCreatedAsync(
                "window.__THESISLOOM_SHELL__ = { platform: 'windows' };");

            core.WebMessageReceived += OnWebMessage;
            core.NavigationCompleted += async (s, e) => await SyncThemeFromPageAsync();
            core.Navigate(_appUrl);
        }
        catch (Exception ex)
        {
            MessageBox.Show(
                "桌面界面初始化失败（WebView2）：\n" + ex.Message +
                "\n\n请确认系统已安装 Microsoft Edge WebView2 Runtime。",
                "ThesisLoom", MessageBoxButtons.OK, MessageBoxIcon.Warning);
            Close();
        }
    }

    private async Task SyncThemeFromPageAsync()
    {
        try
        {
            string raw = await _view.CoreWebView2.ExecuteScriptAsync(
                "document.documentElement.getAttribute('data-theme') || ''");
            string theme = raw == null ? "" : raw.Trim('"');
            if (theme == "mono-light") ApplyThemeColors(true);
            else if (theme == "mono-dark") ApplyThemeColors(false);
        }
        catch { }
    }

    private void PostMaximizedState()
    {
        try
        {
            if (_view == null || _view.CoreWebView2 == null) return;
            string json = WindowState == FormWindowState.Maximized ? "{\"maximized\":true}" : "{\"maximized\":false}";
            _view.CoreWebView2.PostWebMessageAsJson(json);
        }
        catch { }
    }

    private void OnWebMessage(object sender, CoreWebView2WebMessageReceivedEventArgs e)
    {
        string message;
        try { message = e.TryGetWebMessageAsString(); } catch { return; }
        switch (message)
        {
            case "minimize":
                WindowState = FormWindowState.Minimized;
                break;
            case "maximize":
                WindowState = WindowState == FormWindowState.Maximized ? FormWindowState.Normal : FormWindowState.Maximized;
                break;
            case "close":
                Close();
                break;
            case "drag":
                ReleaseCapture();
                SendMessage(Handle, 0x00A1, (IntPtr)HTCAPTION, IntPtr.Zero);
                break;
            case "theme:light":
                ApplyThemeColors(true);
                break;
            case "theme:dark":
                ApplyThemeColors(false);
                break;
            case "fullscreen":
                ToggleFullscreen();
                break;
        }
    }

    private void ToggleFullscreen()
    {
        if (!_fullscreen)
        {
            _restoreBounds = Bounds;
            if (WindowState != FormWindowState.Normal) WindowState = FormWindowState.Normal;
            var b = Screen.FromHandle(Handle).Bounds;
            Bounds = new Rectangle(b.Left, b.Top, b.Width, b.Height);
            _fullscreen = true;
        }
        else
        {
            _fullscreen = false;
            Bounds = _restoreBounds;
        }
        PostMaximizedState();
    }

    protected override void OnResize(EventArgs e)
    {
        base.OnResize(e);
        var state = WindowState;
        if (!_fullscreen && !_restoring)
        {
            if (state == FormWindowState.Normal && _lastState == FormWindowState.Maximized && !_pendingRestore)
            {
                _pendingRestore = true;
                var target = _normalBounds;
                BeginInvoke(new Action(() =>
                {
                    _pendingRestore = false;
                    if (WindowState == FormWindowState.Normal && !_fullscreen) ApplyNormalBounds(target);
                }));
            }
            else if (state == FormWindowState.Normal && !_pendingRestore)
            {
                _normalBounds = Bounds;
            }
        }
        _lastState = state;
        try
        {
            int round = (WindowState == FormWindowState.Maximized || _fullscreen) ? 1 : 2;
            DwmSetWindowAttribute(Handle, 33, ref round, sizeof(int));
        }
        catch { }
    }

    protected override CreateParams CreateParams
    {
        get
        {
            var cp = base.CreateParams;
            cp.Style |= 0x00040000; // WS_THICKFRAME
            return cp;
        }
    }

    protected override void WndProc(ref Message m)
    {
        if (m.Msg == WM_NCCALCSIZE && m.WParam != IntPtr.Zero)
        {
            m.Result = IntPtr.Zero;
            return;
        }
        if (m.Msg == WM_NCHITTEST)
        {
            base.WndProc(ref m);
            if (WindowState == FormWindowState.Maximized || _fullscreen) return;
            if ((int)m.Result == 1)
            {
                Point p = PointToClient(new Point(
                    unchecked((short)(long)m.LParam),
                    unchecked((short)((long)m.LParam >> 16))));
                bool left = p.X <= RESIZE_EDGE;
                bool right = p.X >= ClientSize.Width - RESIZE_EDGE;
                bool top = p.Y <= RESIZE_EDGE;
                bool bottom = p.Y >= ClientSize.Height - RESIZE_EDGE;
                if (top && left) m.Result = (IntPtr)HTTOPLEFT;
                else if (top && right) m.Result = (IntPtr)HTTOPRIGHT;
                else if (bottom && left) m.Result = (IntPtr)HTBOTTOMLEFT;
                else if (bottom && right) m.Result = (IntPtr)HTBOTTOMRIGHT;
                else if (left) m.Result = (IntPtr)HTLEFT;
                else if (right) m.Result = (IntPtr)HTRIGHT;
                else if (top) m.Result = (IntPtr)HTTOP;
                else if (bottom) m.Result = (IntPtr)HTBOTTOM;
            }
            return;
        }
        if (m.Msg == WM_GETMINMAXINFO)
        {
            var info = (MINMAXINFO)Marshal.PtrToStructure(m.LParam, typeof(MINMAXINFO));
            var area = Screen.FromHandle(Handle).WorkingArea;
            info.ptMaxPosition.X = area.Left;
            info.ptMaxPosition.Y = area.Top;
            info.ptMaxSize.X = area.Width;
            info.ptMaxSize.Y = area.Height;
            Marshal.StructureToPtr(info, m.LParam, true);
        }
        base.WndProc(ref m);
    }

    private void ApplyThemeColors(bool light)
    {
        _light = light;
        BackColor = light ? Color.FromArgb(0xF5, 0xF5, 0xF4) : Color.FromArgb(0x09, 0x09, 0x0B);
        try
        {
            int border = light ? unchecked((int)0x00E7E4E4) : unchecked((int)0x002A2727);
            DwmSetWindowAttribute(Handle, 34, ref border, sizeof(int));
            int dark = light ? 0 : 1;
            DwmSetWindowAttribute(Handle, 20, ref dark, sizeof(int));
        }
        catch { }
    }

    private void ApplyFramePolish()
    {
        try
        {
            int round = 2;
            DwmSetWindowAttribute(Handle, 33, ref round, sizeof(int));
            ApplyThemeColors(_light);
        }
        catch { }
    }

    private void ApplyNormalBounds(Rectangle target)
    {
        if (target.Width < 320 || target.Height < 240) return;
        _restoring = true;
        try
        {
            SetWindowPos(Handle, IntPtr.Zero, target.Left, target.Top, target.Width, target.Height, 0x0004 | 0x0010);
            _normalBounds = target;
        }
        finally { _restoring = false; }
    }

    protected override void OnDpiChanged(DpiChangedEventArgs e)
    {
        base.OnDpiChanged(e);
        ApplyFramePolish();
    }

    [StructLayout(LayoutKind.Sequential)] private struct POINT { public int X; public int Y; }
    [StructLayout(LayoutKind.Sequential)] private struct MINMAXINFO { public POINT ptReserved; public POINT ptMaxSize; public POINT ptMaxPosition; public POINT ptMinTrackSize; public POINT ptMaxTrackSize; }
    [DllImport("user32.dll")] private static extern bool SetWindowPos(IntPtr hWnd, IntPtr hWndInsertAfter, int x, int y, int cx, int cy, uint flags);
    [DllImport("user32.dll")] private static extern bool ReleaseCapture();
    [DllImport("user32.dll")] private static extern IntPtr SendMessage(IntPtr hWnd, int msg, IntPtr wParam, IntPtr lParam);
    [DllImport("dwmapi.dll")] private static extern int DwmSetWindowAttribute(IntPtr hwnd, int attr, ref int value, int size);
}
