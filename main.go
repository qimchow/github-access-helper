// Package main 实现 GitHub 访问助手：为本机挑选当前最快的 GitHub 可用 IP 并写入 hosts。
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	appName    = "GitHub 访问助手"
	version    = "1.0.0"
	blockStart = "# >>> GitHubHelper BEGIN >>>"
	blockEnd   = "# <<< GitHubHelper END <<<"
)

// domainDef 需要优化的域名，fallback 为内置备用 IP（DoH 全部失败时兜底）。
type domainDef struct {
	Host     string
	Fallback []string
}

var domainList = []domainDef{
	{"github.com", []string{"20.205.243.166", "140.82.112.3", "140.82.113.3", "140.82.116.3", "20.27.177.113"}},
	{"api.github.com", []string{"20.205.243.168", "140.82.112.6", "140.82.113.6", "140.82.116.6"}},
	{"gist.github.com", []string{"20.205.243.168", "140.82.112.4", "140.82.113.4"}},
	{"codeload.github.com", []string{"20.205.243.165", "140.82.112.9", "140.82.113.9", "140.82.116.9"}},
	{"raw.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"gist.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"objects.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"release-assets.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"media.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"avatars.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"camo.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"user-images.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"private-user-images.githubusercontent.com", []string{"185.199.108.133", "185.199.109.133", "185.199.110.133", "185.199.111.133"}},
	{"github.githubassets.com", []string{"185.199.108.154", "185.199.109.154", "185.199.110.154", "185.199.111.154"}},
	{"assets-cdn.github.com", []string{"185.199.108.153", "185.199.109.153", "185.199.110.153", "185.199.111.153"}},
	{"collector.github.com", []string{"20.205.243.173", "140.82.112.21", "140.82.113.21"}},
}

// dohProviders 国内可直连的 DoH（DNS over HTTPS）解析服务。
var dohProviders = []string{
	"https://dns.alidns.com/resolve",
	"https://doh.pub/dns-query",
}

// Result 单个域名的优选结果。
type Result struct {
	Host     string `json:"host"`
	IP       string `json:"ip"`
	Latency  int    `json:"latency"`
	OK       bool   `json:"ok"`
	Source   string `json:"source"`
	Note     string `json:"note"`
	Cands    int    `json:"cands"`
	Verified bool   `json:"verified"`
}

// State 前端轮询的状态快照。
type State struct {
	App         string   `json:"app"`
	Version     string   `json:"version"`
	Admin       bool     `json:"admin"`
	HostsPath   string   `json:"hostsPath"`
	Running     bool     `json:"running"`
	Write       bool     `json:"write"`
	Results     []Result `json:"results"`
	LastRun     string   `json:"lastRun"`
	LastSummary string   `json:"lastSummary"`
	AutoMinutes int      `json:"autoMinutes"`
	CleanOthers bool     `json:"cleanOthers"`
	Elapsed     string   `json:"elapsed"`
	Logs        []string `json:"logs"`
	Done        bool     `json:"done"`
}

type config struct {
	AutoMinutes int    `json:"autoMinutes"`
	CleanOthers bool   `json:"cleanOthers"`
	LastRun     string `json:"lastRun"`
}

// App 全局运行时。
type App struct {
	mu       sync.Mutex
	state    State
	cfg      config
	cfgPath  string
	logs     []string
	port     int
	pending  bool
	pendingW bool
	shutdown chan struct{}
}

func (a *App) logf(format string, args ...interface{}) {
	line := time.Now().Format("15:04:05") + "  " + fmt.Sprintf(format, args...)
	a.mu.Lock()
	a.logs = append(a.logs, line)
	if len(a.logs) > 300 {
		a.logs = a.logs[len(a.logs)-300:]
	}
	path := filepath.Join(filepath.Dir(a.cfgPath), "run.log")
	a.mu.Unlock()
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		fmt.Fprintln(f, time.Now().Format("2006-01-02 15:04:05")+"  "+fmt.Sprintf(format, args...))
		f.Close()
	}
}

func (a *App) snapshot() State {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state
	s.Logs = append([]string{}, a.logs...)
	s.App = appName
	s.Version = version
	s.Admin = isAdmin()
	s.HostsPath = hostsFilePath()
	s.AutoMinutes = a.cfg.AutoMinutes
	s.CleanOthers = a.cfg.CleanOthers
	if len(s.Results) > 0 {
		s.Results = append([]Result{}, a.state.Results...)
	}
	return s
}

// ---------- DNS 解析 ----------

type dohAnswer struct {
	Answer []struct {
		Name string `json:"name"`
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

func dohClient() *http.Client {
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	tr := &http.Transport{
		Proxy:               nil,
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		MaxIdleConns:        8,
		IdleConnTimeout:     30 * time.Second,
		ForceAttemptHTTP2:   true,
	}
	return &http.Client{Transport: tr, Timeout: 6 * time.Second}
}

func dohResolve(cl *http.Client, provider, host string) ([]string, error) {
	req, err := http.NewRequest(http.MethodGet, provider+"?name="+host+"&type=A", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("accept", "application/dns-json")
	resp, err := cl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out dohAnswer
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	var ips []string
	for _, ans := range out.Answer {
		if ans.Type == 1 && net.ParseIP(ans.Data) != nil {
			ips = append(ips, ans.Data)
		}
	}
	return ips, nil
}

func providerName(p string) string {
	switch {
	case strings.Contains(p, "alidns"):
		return "阿里DoH"
	case strings.Contains(p, "doh.pub"):
		return "DNSPod DoH"
	default:
		return "DoH"
	}
}

// candidates 汇总 DoH、本地 DNS 与内置 IP 池的候选地址。
func candidates(host string, fallback []string) ([]string, map[string]string) {
	var mu sync.Mutex
	src := map[string]string{}
	seen := map[string]bool{}
	var out []string
	add := func(ip, source string) {
		mu.Lock()
		defer mu.Unlock()
		if seen[ip] {
			return
		}
		seen[ip] = true
		src[ip] = source
		out = append(out, ip)
	}

	cl := dohClient()
	var wg sync.WaitGroup
	for _, p := range dohProviders {
		wg.Add(1)
		go func(p string) {
			defer wg.Done()
			ips, err := dohResolve(cl, p, host)
			if err != nil {
				return
			}
			for _, ip := range ips {
				add(ip, providerName(p))
			}
		}(p)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		addrs, err := net.DefaultResolver.LookupHost(ctx, host)
		if err != nil {
			return
		}
		for _, ip := range addrs {
			if net.ParseIP(ip) != nil {
				add(ip, "本地DNS")
			}
		}
	}()
	wg.Wait()

	for _, ip := range fallback {
		add(ip, "内置")
	}
	return out, src
}

// probe 通过真实 TLS 握手验证 IP 是否可用于该域名，并测量握手耗时。
func probe(host, ip string, timeout time.Duration) (int, error) {
	start := time.Now()
	d := &net.Dialer{Timeout: timeout}
	conn, err := d.Dial("tcp", net.JoinHostPort(ip, "443"))
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return 0, err
	}
	tc := tls.Client(conn, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	if err := tc.Handshake(); err != nil {
		return 0, err
	}
	ms := int(time.Since(start).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	return ms, nil
}

type probeResult struct {
	ip  string
	ms  int
	err error
}

// probeAll 并发握手全部候选 IP，返回可用列表并按延迟升序排列。
func probeAll(host string, ips []string) []probeResult {
	sem := make(chan struct{}, 14)
	ch := make(chan probeResult, len(ips))
	for _, ip := range ips {
		sem <- struct{}{}
		go func(ip string) {
			defer func() { <-sem }()
			ms, err := probe(host, ip, 2500*time.Millisecond)
			ch <- probeResult{ip, ms, err}
		}(ip)
	}
	var ok []probeResult
	for i := 0; i < len(ips); i++ {
		if p := <-ch; p.err == nil {
			ok = append(ok, p)
		}
	}
	sort.Slice(ok, func(i, j int) bool { return ok[i].ms < ok[j].ms })
	return ok
}

func resolveHost(host string, fallback []string) Result {
	res := Result{Host: host, Latency: -1}
	ips, src := candidates(host, fallback)
	res.Cands = len(ips)
	if len(ips) == 0 {
		res.Note = "无可用候选 IP"
		return res
	}
	if len(ips) > 14 {
		ips = ips[:14]
	}

	okList := probeAll(host, ips)
	if len(okList) == 0 {
		// 握手被临时重置时再试一轮，这类失败往往是瞬时的
		time.Sleep(300 * time.Millisecond)
		okList = probeAll(host, ips)
	}
	if len(okList) == 0 {
		res.Note = "所有候选 IP 均握手失败"
		return res
	}
	best := okList[0]
	res.IP = best.ip
	res.Latency = best.ms
	res.OK = true
	res.Verified = true
	res.Source = src[best.ip]
	res.Note = fmt.Sprintf("%d 个候选，%d 个可用", len(ips), len(okList))
	return res
}

func resolveAll() []Result {
	results := make([]Result, len(domainList))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for i, d := range domainList {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, d domainDef) {
			defer wg.Done()
			defer func() { <-sem }()
			results[i] = resolveHost(d.Host, d.Fallback)
		}(i, d)
	}
	wg.Wait()
	return results
}

// ---------- hosts 读写 ----------

// buildBlock 生成托管区块。keep 中保存上一次写入的记录，用于本轮测速失败时兜底。
func buildBlock(results []Result, keep map[string]string) (string, map[string]string) {
	kept := map[string]string{}
	var b strings.Builder
	b.WriteString(blockStart + "\n")
	b.WriteString("# 由 " + appName + " 自动生成 · " + time.Now().Format("2006-01-02 15:04:05") + "\n")
	b.WriteString("# 请不要手动编辑此区块；如需还原请点击工具里的「恢复默认」\n")
	for _, r := range results {
		if r.OK && net.ParseIP(r.IP) != nil {
			b.WriteString(fmt.Sprintf("%-42s %s\n", r.IP, r.Host))
			continue
		}
		if ip, ok := keep[r.Host]; ok && net.ParseIP(ip) != nil {
			b.WriteString(fmt.Sprintf("%-42s %s\n", ip, r.Host))
			kept[r.Host] = ip
		}
	}
	b.WriteString(blockEnd + "\n")
	return b.String(), kept
}

func stripBlock(content string) string {
	var out []string
	inside := false
	for _, ln := range strings.Split(content, "\n") {
		t := strings.TrimSpace(ln)
		if t == blockStart {
			inside = true
			continue
		}
		if t == blockEnd {
			inside = false
			continue
		}
		if inside {
			continue
		}
		out = append(out, ln)
	}
	return strings.Join(out, "\n")
}

// parseManagedBlock 解析当前 hosts 中由本工具写入的记录。
func parseManagedBlock(content string) map[string]string {
	out := map[string]string{}
	inside := false
	for _, ln := range strings.Split(content, "\n") {
		t := strings.TrimSpace(ln)
		if t == blockStart {
			inside = true
			continue
		}
		if t == blockEnd {
			inside = false
			continue
		}
		if !inside || t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Fields(t)
		if len(f) >= 2 && net.ParseIP(f[0]) != nil {
			out[strings.ToLower(f[1])] = f[0]
		}
	}
	return out
}

var githubTokens = []string{"github.com", "githubusercontent.com", "githubassets.com", "github.io"}

func looksGitHubLine(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return false
	}
	fields := strings.Fields(t)
	if len(fields) < 2 || net.ParseIP(fields[0]) == nil {
		return false
	}
	host := strings.ToLower(fields[1])
	for _, tok := range githubTokens {
		if strings.Contains(host, tok) {
			return true
		}
	}
	return false
}

func writeFileAtomic(path, content string) error {
	tmp := path + ".ghh.tmp"
	if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return os.WriteFile(path, []byte(content), 0o644)
	}
	return nil
}

// applyHosts 写入托管区块，返回被停用的旧记录条数。
func applyHosts(path, block string, cleanOthers bool) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	content := strings.ReplaceAll(stripBlock(string(raw)), "\r\n", "\n")

	comments := 0
	var kept []string
	for _, ln := range strings.Split(content, "\n") {
		if cleanOthers && looksGitHubLine(ln) {
			kept = append(kept, "# [已停用] "+strings.TrimSpace(ln))
			comments++
			continue
		}
		kept = append(kept, ln)
	}

	body := strings.TrimRight(strings.Join(kept, "\n"), "\n")
	var b strings.Builder
	b.WriteString(body)
	if body != "" {
		b.WriteString("\n\n")
	}
	b.WriteString(block)
	final := strings.ReplaceAll(b.String(), "\n", nl)

	// 首次运行备份原始 hosts
	bak := path + ".githubhelper.bak"
	if _, err := os.Stat(bak); os.IsNotExist(err) && len(raw) > 0 {
		os.WriteFile(bak, raw, 0o644)
	}
	return comments, writeFileAtomic(path, final)
}

// restoreHosts 移除托管区块并还原被停用的记录。
func restoreHosts(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := strings.ReplaceAll(stripBlock(string(raw)), "\r\n", "\n")
	var kept []string
	for _, ln := range strings.Split(content, "\n") {
		s := strings.TrimSpace(ln)
		if strings.HasPrefix(s, "# [已停用] ") {
			kept = append(kept, strings.TrimPrefix(s, "# [已停用] "))
			continue
		}
		kept = append(kept, ln)
	}
	final := strings.TrimRight(strings.Join(kept, "\n"), "\n")
	if final != "" {
		final += "\n"
	}
	return writeFileAtomic(path, strings.ReplaceAll(final, "\n", nl))
}

// ---------- 任务 ----------

func (a *App) runJob(write bool) {
	a.mu.Lock()
	if a.state.Running {
		a.pending = true
		a.pendingW = a.pendingW || write
		a.mu.Unlock()
		a.logf("已有任务在执行，本次请求已排队")
		return
	}
	a.state.Running = true
	a.state.Write = write
	a.state.Done = false
	a.state.Results = nil
	a.mu.Unlock()

	start := time.Now()
	mode := "仅测速"
	if write {
		mode = "测速并写入 hosts"
	}
	a.logf("开始测速：%d 个域名（%s）", len(domainList), mode)

	results := resolveAll()
	okCount := 0
	for _, r := range results {
		if r.OK {
			okCount++
		}
	}
	a.logf("测速完成：%d/%d 个域名可用，用时 %.1fs", okCount, len(results), time.Since(start).Seconds())

	summary := fmt.Sprintf("测速完成：%d/%d 个域名可用", okCount, len(results))
	if write {
		if !isAdmin() {
			summary = "写入失败：需要管理员权限"
			a.logf("%s", summary)
		} else {
			path := hostsFilePath()
			prev := map[string]string{}
			if raw, rerr := os.ReadFile(path); rerr == nil {
				prev = parseManagedBlock(string(raw))
			}
			block, kept := buildBlock(results, prev)
			if len(kept) > 0 {
				a.logf("有 %d 个域名本次测速失败，已沿用上次记录", len(kept))
			}
			comments, err := applyHosts(path, block, a.cfg.CleanOthers)
			if err != nil {
				summary = "写入 hosts 失败：" + err.Error()
				a.logf("%s", summary)
			} else {
				if err := flushDNS(); err != nil {
					a.logf("刷新 DNS 缓存失败：%v", err)
				} else {
					a.logf("已刷新系统 DNS 缓存")
				}
				summary = fmt.Sprintf("已写入 %d 条记录到 hosts", okCount)
				if comments > 0 {
					summary += fmt.Sprintf("，停用旧记录 %d 条", comments)
				}
				a.logf("%s（%s）", summary, path)
			}
		}
	}

	a.cfg.LastRun = time.Now().Format("2006-01-02 15:04:05")
	a.saveConfig()

	a.mu.Lock()
	a.state.Results = results
	a.state.Running = false
	a.state.Done = true
	a.state.LastRun = a.cfg.LastRun
	a.state.LastSummary = summary
	a.state.Elapsed = fmt.Sprintf("%.1fs", time.Since(start).Seconds())
	queued, queuedWrite := a.pending, a.pendingW
	a.pending, a.pendingW = false, false
	a.mu.Unlock()

	if queued {
		a.runJob(queuedWrite)
	}
}

func (a *App) saveConfig() {
	data, err := json.MarshalIndent(a.cfg, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(a.cfgPath, data, 0o644)
}

func loadConfig(path string) config {
	cfg := config{CleanOthers: true}
	if b, err := os.ReadFile(path); err == nil {
		json.Unmarshal(b, &cfg)
	}
	return cfg
}

// ---------- HTTP ----------

func (a *App) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(indexHTML))
	})
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(faviconPNG)
	})
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(a.snapshot())
	})
	mux.HandleFunc("/api/run", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Write bool `json:"write"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		go a.runJob(body.Write)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AutoMinutes int  `json:"autoMinutes"`
			CleanOthers bool `json:"cleanOthers"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		a.mu.Lock()
		a.cfg.AutoMinutes = body.AutoMinutes
		a.cfg.CleanOthers = body.CleanOthers
		a.mu.Unlock()
		a.saveConfig()
		a.logf("设置已更新：自动刷新 %d 分钟，清理旧记录=%v", body.AutoMinutes, body.CleanOthers)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/api/restore", func(w http.ResponseWriter, r *http.Request) {
		if err := restoreHosts(hostsFilePath()); err != nil {
			a.logf("恢复失败：%v", err)
			w.WriteHeader(http.StatusInternalServerError)
			w.Write([]byte(`{"ok":false}`))
			return
		}
		flushDNS()
		a.logf("已恢复 hosts 默认内容（移除了本工具写入的记录）")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("/api/exit", func(w http.ResponseWriter, r *http.Request) {
		a.logf("收到退出指令，工具即将关闭")
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Write([]byte(`{"ok":true}`))
		go func() {
			time.Sleep(300 * time.Millisecond)
			close(a.shutdown)
		}()
	})
	return mux
}

func (a *App) autoLoop() {
	for {
		a.mu.Lock()
		minutes := a.cfg.AutoMinutes
		a.mu.Unlock()
		wait := 30 * time.Second
		if minutes > 0 {
			wait = time.Duration(minutes) * time.Minute
		}
		select {
		case <-a.shutdown:
			return
		case <-time.After(wait):
			a.mu.Lock()
			minutes = a.cfg.AutoMinutes
			running := a.state.Running
			a.mu.Unlock()
			if minutes > 0 && !running {
				a.logf("定时任务触发：每 %d 分钟自动刷新", minutes)
				a.runJob(true)
			}
		}
	}
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "-v":
			fmt.Printf("%s v%s\n", appName, version)
			return
		}
	}
	hideConsole()

	dir := configDir()
	os.MkdirAll(dir, 0o755)
	portFile := filepath.Join(dir, "port.txt")

	if os.Getenv("GHH_NO_ELEVATE") != "1" && !isAdmin() {
		if err := elevate(); err == nil {
			return
		}
	}

	if !acquireSingleInstance() {
		if b, err := os.ReadFile(portFile); err == nil {
			if _, cerr := strconv.Atoi(strings.TrimSpace(string(b))); cerr == nil {
				openBrowser("http://127.0.0.1:" + strings.TrimSpace(string(b)) + "/")
				time.Sleep(500 * time.Millisecond)
				return
			}
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		messageBox(appName, "启动本地界面服务失败："+err.Error())
		return
	}
	port := ln.Addr().(*net.TCPAddr).Port
	os.WriteFile(portFile, []byte(strconv.Itoa(port)), 0o644)

	app := &App{
		cfgPath:  filepath.Join(dir, "config.json"),
		shutdown: make(chan struct{}),
		port:     port,
	}
	app.cfg = loadConfig(app.cfgPath)
	app.state = State{App: appName, Version: version, LastRun: app.cfg.LastRun}
	app.logf("工具启动，界面地址 http://127.0.0.1:%d/", port)
	if !isAdmin() {
		app.logf("警告：当前没有管理员权限，无法写入 hosts（测速功能仍可用）")
	}

	srv := &http.Server{Handler: app.handler()}
	go func() {
		<-app.shutdown
		// 若正在测速/写入，等它收尾，避免 hosts 写到一半
		for i := 0; i < 150; i++ {
			app.mu.Lock()
			running := app.state.Running
			app.mu.Unlock()
			if !running {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(ctx)
		os.Exit(0)
	}()
	go app.autoLoop()
	if os.Getenv("GHH_NO_BROWSER") != "1" {
		go func() {
			time.Sleep(250 * time.Millisecond)
			openBrowser(fmt.Sprintf("http://127.0.0.1:%d/", port))
		}()
	}
	go func() {
		time.Sleep(400 * time.Millisecond)
		app.runJob(false)
	}()

	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		app.logf("服务异常退出：%v", err)
	}
}
