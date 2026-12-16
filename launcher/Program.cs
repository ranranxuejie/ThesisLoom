using System;
using System.Diagnostics;
using System.IO;
using System.Net;
using System.Net.Http;
using System.Net.Sockets;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Threading;
using System.Windows.Forms;

internal static class Program
{
    private static string _runtimeDir;

    [DllImport("user32.dll")]
    private static extern bool SetProcessDPIAware();

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern bool SetDllDirectory(string lpPathName);

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern IntPtr LoadLibrary(string lpFileName);

    [STAThread]
    private static void Main(string[] args)
    {
        try { SetProcessDPIAware(); } catch { }
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);

        AppDomain.CurrentDomain.AssemblyResolve += ResolveEmbeddedAssembly;

        try
        {
            _runtimeDir = ExtractRuntimeFiles();
            SetDllDirectory(_runtimeDir);
            string loader = Path.Combine(_runtimeDir, "WebView2Loader.dll");
            if (File.Exists(loader)) LoadLibrary(loader);
        }
        catch (Exception ex)
        {
            MessageBox.Show("初始化运行时失败：\n" + ex.Message, "ThesisLoom", MessageBoxButtons.OK, MessageBoxIcon.Error);
            return;
        }

        string here = AppDomain.CurrentDomain.BaseDirectory;
        string workspace = ResolveWorkspaceRoot(here);
        int port = FindAvailablePort(18765);
        string appUrl = "http://127.0.0.1:" + port + "/";
        bool smoke = (args != null && Array.Exists(args, a => string.Equals(a, "--smoke-check", StringComparison.OrdinalIgnoreCase)))
            || Environment.GetEnvironmentVariable("THESISLOOM_SMOKE_HEADLESS") == "1";

        Process backend = null;
        try
        {
            backend = StartEmbeddedBackend(_runtimeDir, workspace, port);
            if (!WaitBackendReady(appUrl + "api/v3/workspace", 15000))
            {
                if (!smoke)
                {
                    MessageBox.Show("本地后端启动超时（15 秒）。\n工作区：" + workspace, "ThesisLoom", MessageBoxButtons.OK, MessageBoxIcon.Warning);
                }
                Environment.ExitCode = 1;
                return;
            }
            if (smoke)
            {
                Console.WriteLine("{\"ok\":true,\"port\":" + port + ",\"workspace\":" + EscapeJson(workspace) + "}");
                return;
            }
            RunDesktopWindow(appUrl);
        }
        finally
        {
            StopProcessQuietly(backend);
        }
    }

    [MethodImpl(MethodImplOptions.NoInlining)]
    private static void RunDesktopWindow(string appUrl)
    {
        Application.Run(new ShellForm(appUrl));
    }

    private static Assembly ResolveEmbeddedAssembly(object sender, ResolveEventArgs args)
    {
        string shortName = new AssemblyName(args.Name).Name + ".dll";
        using (var s = Assembly.GetExecutingAssembly().GetManifestResourceStream(shortName))
        {
            if (s == null) return null;
            byte[] buf = new byte[s.Length];
            int off = 0;
            while (off < buf.Length)
            {
                int n = s.Read(buf, off, buf.Length - off);
                if (n <= 0) break;
                off += n;
            }
            return Assembly.Load(buf);
        }
    }

    private static string ExtractRuntimeFiles()
    {
        string verTag = typeof(Program).Module.ModuleVersionId.ToString("N").Substring(0, 12);
        string dir = Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
            "ThesisLoom", "runtime", verTag);
        Directory.CreateDirectory(dir);
        ExtractResourceIfMissing("WebView2Loader.dll", Path.Combine(dir, "WebView2Loader.dll"));
        ExtractResourceIfMissing("ThesisLoomBackend.exe", Path.Combine(dir, "ThesisLoomBackend.exe"));
        return dir;
    }

    private static void ExtractResourceIfMissing(string resourceName, string targetPath)
    {
        using (var s = Assembly.GetExecutingAssembly().GetManifestResourceStream(resourceName))
        {
            if (s == null) throw new InvalidOperationException("Missing embedded resource: " + resourceName);
            if (File.Exists(targetPath) && new FileInfo(targetPath).Length == s.Length) return;
            string tmp = targetPath + ".tmp";
            using (var fs = new FileStream(tmp, FileMode.Create, FileAccess.Write, FileShare.None))
            {
                s.CopyTo(fs);
            }
            if (File.Exists(targetPath)) File.Delete(targetPath);
            File.Move(tmp, targetPath);
        }
    }

    private static string ResolveWorkspaceRoot(string exeDir)
    {
        string env = (Environment.GetEnvironmentVariable("THESISLOOM_WORKSPACE_ROOT") ?? "").Trim();
        if (env.Length > 0) return env;
        string cur = Path.GetFullPath(exeDir.TrimEnd('\\', '/'));
        for (int i = 0; i < 3 && !string.IsNullOrEmpty(cur); i++)
        {
            if (Directory.Exists(Path.Combine(cur, "projects")) || Directory.Exists(Path.Combine(cur, "inputs")))
            {
                return cur;
            }
            DirectoryInfo parent = Directory.GetParent(cur);
            cur = parent != null ? parent.FullName : null;
        }
        string fallback = Path.Combine(
            Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),
            "ThesisLoom", "workspace");
        Directory.CreateDirectory(fallback);
        return fallback;
    }

    private static int FindAvailablePort(int preferred)
    {
        for (int p = preferred; p < preferred + 40; p++)
        {
            try
            {
                var l = new TcpListener(IPAddress.Loopback, p);
                l.Start();
                l.Stop();
                return p;
            }
            catch { }
        }
        var any = new TcpListener(IPAddress.Loopback, 0);
        any.Start();
        int assigned = ((IPEndPoint)any.LocalEndpoint).Port;
        any.Stop();
        return assigned;
    }

    private static Process StartEmbeddedBackend(string runtimeDir, string workspace, int port)
    {
        string exePath = Path.Combine(runtimeDir, "ThesisLoomBackend.exe");
        var psi = new ProcessStartInfo
        {
            FileName = exePath,
            Arguments = "--host 127.0.0.1 --port " + port,
            WorkingDirectory = workspace,
            UseShellExecute = false,
            CreateNoWindow = true,
        };
        psi.EnvironmentVariables["THESISLOOM_WORKSPACE_ROOT"] = workspace;
        return Process.Start(psi);
    }

    private static bool WaitBackendReady(string url, int timeoutMs)
    {
        var sw = Stopwatch.StartNew();
        using (var client = new HttpClient { Timeout = TimeSpan.FromMilliseconds(900) })
        {
            while (sw.ElapsedMilliseconds < timeoutMs)
            {
                try
                {
                    using (var resp = client.GetAsync(url).GetAwaiter().GetResult())
                    {
                        if (resp.IsSuccessStatusCode) return true;
                    }
                }
                catch { }
                Thread.Sleep(120);
            }
        }
        return false;
    }

    private static void StopProcessQuietly(Process p)
    {
        if (p == null) return;
        try { if (!p.HasExited) p.Kill(); } catch { }
        try { p.Dispose(); } catch { }
    }

    private static string EscapeJson(string s)
    {
        return "\"" + s.Replace("\\", "\\\\").Replace("\"", "\\\"") + "\"";
    }
}
