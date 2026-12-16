package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"thesisloom/internal/api"
	"thesisloom/internal/appcfg"
	"thesisloom/internal/eval"
	"thesisloom/internal/llm"
	"thesisloom/internal/mcp"
	"thesisloom/internal/workflow"
)

func pickAvailablePort(host string, preferred int) int {
	for p := preferred; p < preferred+40; p++ {
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(p)))
		if err == nil {
			_ = ln.Close()
			return p
		}
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(host, "0"))
	if err == nil {
		addr := ln.Addr().(*net.TCPAddr)
		_ = ln.Close()
		return addr.Port
	}
	return preferred
}

func waitHTTPReady(urlStr string, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	cl := &http.Client{Timeout: 1500 * time.Millisecond}
	for time.Now().Before(deadline) {
		resp, err := cl.Get(urlStr)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	return false
}

func findAppBrowser() string {
	candidates := []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	}
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			return c
		}
	}
	for _, bin := range []string{"msedge", "chrome"} {
		if p, err := exec.LookPath(bin); err == nil {
			return p
		}
	}
	return ""
}

func main() {
	host := flag.String("host", "127.0.0.1", "HTTP host")
	portFlag := flag.Int("port", 18765, "preferred HTTP port")
	interaction := flag.String("interaction", "web", "workflow interaction mode (web|cli)")
	noUI := flag.Bool("no-ui", false, "run backend server without launching browser window")
	runMCP := flag.Bool("mcp", false, "run MCP server instead of desktop web app")
	mcpTransport := flag.String("transport", "stdio", "MCP transport (stdio|sse)")
	mcpPort := flag.Int("mcp-port", 18770, "MCP SSE port")
	runEval := flag.Bool("eval", false, "run offline v2 ablation evaluation")
	flag.Parse()

	// 全局超参数（上下文窗口、重试、温度、字号等）在启动时注入运行时
	llm.SetDefaultTemperature(appcfg.Load().Temperature)

	ctx, stopSig := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSig()

	if *runEval {
		res, err := eval.RunOfflineEvaluation("")
		if err != nil {
			fmt.Fprintf(os.Stderr, "| [ERROR] eval failed: %v\n", err)
			os.Exit(1)
		}
		b, _ := json.MarshalIndent(res, "", "  ")
		fmt.Println(string(b))
		return
	}

	if *runMCP {
		srv := mcp.NewMCPServer(nil, "mcp", "")
		if strings.ToLower(*mcpTransport) == "sse" {
			addr := net.JoinHostPort(*host, strconv.Itoa(*mcpPort))
			fmt.Printf("| ThesisLoom MCP SSE server listening on http://%s/sse\n", addr)
			httpSrv := &http.Server{Addr: addr, Handler: srv.NewSSEHandler()}
			go func() {
				<-ctx.Done()
				_ = httpSrv.Shutdown(context.Background())
			}()
			_ = httpSrv.ListenAndServe()
			return
		}
		srv.RunStdio(ctx, os.Stdin, os.Stdout)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(*interaction))
	if mode != "cli" {
		mode = "web"
	}
	port := pickAvailablePort(*host, *portFlag)
	appURL := fmt.Sprintf("http://%s:%d/", *host, port)

	go func() {
		for ctx.Err() == nil {
			if err := workflow.RunWorkflowSafely(ctx, mode); err == nil {
				return
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
			}
		}
	}()

	httpSrv := &http.Server{
		Addr:    net.JoinHostPort(*host, strconv.Itoa(port)),
		Handler: api.NewHandler(),
	}
	go func() {
		_ = httpSrv.ListenAndServe()
	}()

	waitHTTPReady(fmt.Sprintf("http://%s:%d/api/state", *host, port), 10*time.Second)
	fmt.Printf("| ThesisLoom running at %s\n", appURL)

	var profileDir string
	if *noUI {
		<-ctx.Done()
	} else if browser := findAppBrowser(); browser != "" {
		if tmp, err := os.MkdirTemp("", "thesisloom_ui_*"); err == nil {
			profileDir = tmp
		}
		args := []string{"--app=" + appURL, "--window-size=1480,940", "--no-first-run", "--no-default-browser-check"}
		if profileDir != "" {
			args = append(args, "--user-data-dir="+profileDir)
		}
		cmd := exec.Command(browser, args...)
		_ = cmd.Start()
		waitCh := make(chan error, 1)
		go func() { waitCh <- cmd.Wait() }()
		select {
		case <-ctx.Done():
			if cmd.Process != nil {
				_ = cmd.Process.Kill()
			}
		case <-waitCh:
		}
	} else {
		_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", appURL).Start()
		<-ctx.Done()
	}

	stopSig()
	shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	if profileDir != "" {
		_ = os.RemoveAll(filepath.Clean(profileDir))
	}
}
