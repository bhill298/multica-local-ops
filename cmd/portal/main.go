// The Windows operator's landing page and dashboard proxy.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"crypto/tls"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

//go:embed favicon.ico
var favicon []byte

type config struct {
	CertificateFile, KeyFile                    string
	ManagementAuth                              string
	LanBinding                                  string // Optional interface address with its on-link prefix length.
	Name, Prefix, Directory, Script, PowerShell string
	Home, Daily, Admin, Port                    int
}
type job struct {
	Action   string `json:"action"`
	Running  bool   `json:"running"`
	OK       bool   `json:"ok"`
	Message  string `json:"message"`
	Progress string `json:"progress,omitempty"`
}
type portal struct {
	provisioning bool
	access       managementAccess
	login        *providerLogin
	cfg          config
	key          string
	mu           sync.Mutex
	last         job
}

func (p *portal) authority(h string) string {
	if (p.cfg.CertificateFile != "" && p.cfg.Port != 443) || (p.cfg.CertificateFile == "" && p.cfg.Port != 80) {
		h += fmt.Sprintf(":%d", p.cfg.Port)
	}
	return h
}
func send(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(value)
}
func (p *portal) run(ctx context.Context, action string, remotePower bool) ([]byte, error) {
	pwsh := p.cfg.PowerShell
	if _, err := os.Stat(pwsh); errors.Is(err, os.ErrNotExist) {
		pwsh, err = exec.LookPath("pwsh.exe")
		if err != nil {
			return []byte("Install PowerShell 7.3 or later and rerun Install-Portal.ps1."), err
		}
	}
	cmd := exec.CommandContext(ctx, pwsh, "-NoLogo", "-NoProfile", "-NonInteractive", "-File", p.cfg.Script, "-Name", p.cfg.Name, "-Action", action)
	hide(cmd)
	if remotePower {
		cmd.Args = append(cmd.Args, "-RemotePower")
		var output bytes.Buffer
		cmd.Stderr = &output
		stdout, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		if err = cmd.Start(); err != nil {
			return nil, err
		}
		scanner := bufio.NewScanner(stdout)
		var last string
		for scanner.Scan() {
			last = scanner.Text()
			p.mu.Lock()
			p.last.Progress = last
			p.mu.Unlock()
		}
		if err = cmd.Wait(); err != nil {
			return output.Bytes(), err
		}
		return []byte(last), scanner.Err()
	}
	return cmd.CombinedOutput()
}
func proxy(target, public string) *httputil.ReverseProxy {
	u, _ := url.Parse(target)
	authority := u.Host
	if u.Hostname() == "localhost" {
		u.Host = net.JoinHostPort("127.0.0.1", u.Port())
	}
	rp := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(u)
		r.Out.Host = authority
		r.Out.Header.Del("Forwarded")
		r.Out.Header.Set("X-Forwarded-Proto", "http")
		r.Out.Header.Set("X-Forwarded-Host", authority)
		if r.In.Header.Get("Origin") == public {
			r.Out.Header.Set("Origin", target)
		}
		if v := r.In.Header.Get("Referer"); strings.HasPrefix(v, public+"/") {
			r.Out.Header.Set("Referer", target+strings.TrimPrefix(v, public))
		}
	}, ModifyResponse: func(r *http.Response) error {
		if v := r.Header.Get("Location"); strings.HasPrefix(v, target+"/") {
			r.Header.Set("Location", public+strings.TrimPrefix(v, target))
		}
		if r.Header.Get("Access-Control-Allow-Origin") == target {
			r.Header.Set("Access-Control-Allow-Origin", public)
		}
		return nil
	}, ErrorHandler: func(w http.ResponseWriter, r *http.Request, e error) {
		http.Error(w, "This Multica dashboard is offline. Check the VM on the management page.", 503)
	}}
	return rp
}
func (p *portal) handler() http.Handler {
	return p.namedRoutes(true)
}

func (p *portal) namedRoutes(local bool) http.Handler {
	prefix := p.cfg.Prefix
	current := p.routes(p.authority(prefix+".lan"), p.authority(prefix+"-user.lan"), p.authority(prefix+"-admin.lan"), local)
	home, daily, admin := prefix+".localhost", prefix+"-user.localhost", prefix+"-admin.localhost"
	if !local {
		home = prefix + ".home.arpa"
		daily, admin = "user."+home, "admin."+home
	}
	home, daily, admin = p.authority(home), p.authority(daily), p.authority(admin)
	previous := p.routes(home, daily, admin, local)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch strings.ToLower(r.Host) {
		case home, daily, admin:
			previous.ServeHTTP(w, r)
		default:
			current.ServeHTTP(w, r)
		}
	})
}

func (p *portal) routes(home, daily, admin string, local bool) http.Handler {
	html := page
	if p.key != "" {
		html = bytes.Replace(page, []byte("<html "), []byte("<html data-key-required "), 1)
	}
	if !local {
		html = bytes.Replace(html, []byte("<html "), []byte("<html data-remote "), 1)
	}
	scheme := "http://"
	if p.cfg.CertificateFile != "" {
		scheme = "https://"
	}
	links := map[string]string{"/user": scheme + daily + "/login", "/admin": scheme + admin + "/login"}
	dashboards := map[string]*httputil.ReverseProxy{daily: proxy(fmt.Sprintf("http://localhost:%d", p.cfg.Daily), scheme+daily), admin: proxy(fmt.Sprintf("http://127.0.0.1:%d", p.cfg.Admin), scheme+admin)}
	if p.cfg.CertificateFile != "" {
		dashboards[daily].Transport = p.guestTransport(43130)
		dashboards[admin].Transport = p.guestTransport(43230)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := strings.ToLower(r.Host)
		if d := dashboards[host]; d != nil {
			d.ServeHTTP(w, r)
			return
		}
		legacy := local && (host == fmt.Sprintf("localhost:%d", p.cfg.Home) || host == fmt.Sprintf("127.0.0.1:%d", p.cfg.Home))
		if local && p.cfg.CertificateFile != "" {
			legacy = host == p.authority("localhost") || host == p.authority("127.0.0.1")
		}
		if host != home && !legacy {
			http.Error(w, "Unknown dashboard hostname", 421)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == "GET" || r.Method == "HEAD" {
			if dest, ok := links[r.URL.Path]; ok {
				http.Redirect(w, r, dest, 302)
				return
			}
			if r.URL.Path == "/" || r.URL.Path == "/manage" {
				if legacy && r.URL.Path == "/manage" {
					http.Redirect(w, r, scheme+home+"/manage", 302)
					return
				}
				w.Header().Set("Content-Security-Policy", "default-src 'none'; img-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'")
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				w.Write(html)
				return
			}
			if r.URL.Path == "/portal.js" {
				w.Header().Set("Content-Type", "text/javascript")
				w.Write(js)
				return
			}
			if r.URL.Path == "/favicon.ico" {
				w.Header().Set("Content-Type", "image/x-icon")
				w.Write(favicon)
				return
			}
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		if host != home {
			http.Error(w, "Use the management hostname.", 403)
			return
		}
		if p.key != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+p.key)) != 1 {
			http.Error(w, "Open the operator management shortcut to pair this browser.", 403)
			return
		}
		if r.Method == "POST" && (r.Header.Get("Origin") != scheme+home || r.Header.Get("Content-Type") != "application/json") {
			http.Error(w, "Invalid origin or content type", 403)
			return
		}
		unlocked := r.TLS != nil && p.access.valid(r.Header.Get("X-Management-Session"))
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/unlock":
			if r.TLS == nil {
				http.Error(w, "Use HTTPS to unlock management.", 403)
				return
			}
			p.access.unlock(w, r)
		case r.Method == "POST" && r.URL.Path == "/api/lock":
			token := r.Header.Get("X-Management-Session")
			p.access.lock(token)
			p.mu.Lock()
			if p.login != nil && p.login.owner == token {
				p.login.cancel()
				p.login = nil
			}
			p.mu.Unlock()
			w.WriteHeader(204)
		case r.Method == "POST" && (r.URL.Path == "/api/provider" || r.URL.Path == "/api/agent"):
			if !unlocked {
				http.Error(w, "Unlock management first.", 401)
				return
			}
			if r.URL.Path == "/api/agent" {
				p.agentRequest(w, r)
			} else {
				p.loginRequest(w, r)
			}
		case r.Method == "GET" && r.URL.Path == "/api/job":
			p.mu.Lock()
			j := p.last
			p.mu.Unlock()
			if !local && !unlocked && j.Action != "status" && j.Action != "check" {
				j.Message = ""
				j.Progress = ""
			}
			send(w, j)
		case r.Method == "POST" && r.URL.Path == "/api/action":
			var body struct{ Action string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 256)).Decode(&body) != nil {
				http.Error(w, "Invalid action", 400)
				return
			}
			switch body.Action {
			case "status", "check", "install", "start", "stop", "restart", "boot-on", "boot-off":
			default:
				http.Error(w, "Unknown action", 400)
				return
			}
			sensitive := body.Action != "status" && body.Action != "check"
			if !local && sensitive && !unlocked {
				http.Error(w, "Unlock management first.", 401)
				return
			}
			useTask := sensitive && unlocked && body.Action != "install"
			p.mu.Lock()
			if p.last.Running || (sensitive && (p.provisioning || p.loginActive())) {
				p.mu.Unlock()
				http.Error(w, "An operation is running.", 409)
				return
			}
			p.last = job{Action: body.Action, Running: true}
			p.mu.Unlock()
			go func(a string) {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
				defer cancel()
				b, e := p.run(ctx, a, useTask)
				msg := strings.TrimSpace(string(b))
				if e != nil && msg == "" {
					msg = e.Error()
				}
				if len(msg) > 16000 {
					msg = msg[len(msg)-16000:]
				}
				p.mu.Lock()
				p.last = job{Action: a, OK: e == nil, Message: msg}
				p.mu.Unlock()
			}(body.Action)
			w.WriteHeader(http.StatusAccepted)
		default:
			http.Error(w, "Unsupported request", 405)
		}
	})
}

func (p *portal) lanHandler(binding netip.Prefix) http.Handler {
	routes := p.namedRoutes(false)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !binding.Contains(peer.Addr()) {
			http.Error(w, "Outside the configured LAN subnet.", http.StatusForbidden)
			return
		}
		routes.ServeHTTP(w, r)
	})
}

//go:embed portal.js
var js []byte

func operatorKey(mode, path string) (string, error) {
	switch mode {
	case "local":
		return "", nil
	case "", "key": // Older portal configurations always required a key.
		b, err := os.ReadFile(path)
		if err != nil {
			return "", err
		}
		key := strings.TrimSpace(string(b))
		if decoded, err := hex.DecodeString(key); err == nil && len(decoded) == 32 {
			return key, nil
		}
		return "", errors.New("invalid operator key")
	default:
		return "", errors.New("unknown management authentication mode")
	}
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("Expected portal configuration path")
	}
	var c config
	b, e := os.ReadFile(os.Args[1])
	if e != nil {
		log.Fatal(e)
	}
	if e = json.Unmarshal(b, &c); e != nil {
		log.Fatal(e)
	}
	key, e := operatorKey(c.ManagementAuth, filepath.Join(filepath.Dir(os.Args[1]), "operator.key"))
	if e != nil {
		log.Fatal(e)
	}
	p := portal{cfg: c, key: key}
	p.access.path = filepath.Join(filepath.Dir(os.Args[1]), "management-password.json")
	handler := p.handler()
	var tlsConfig *tls.Config
	if c.CertificateFile != "" || c.KeyFile != "" {
		pair, err := tls.LoadX509KeyPair(c.CertificateFile, c.KeyFile)
		if err != nil {
			log.Fatal(err)
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}}
	}
	serve := func(l net.Listener, h http.Handler) error {
		srv := &http.Server{Handler: h, TLSConfig: tlsConfig, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 90 * time.Second}
		if tlsConfig != nil {
			return srv.ServeTLS(l, "", "")
		}
		return srv.Serve(l)
	}
	ports := []int{c.Port}
	if tlsConfig == nil && c.Port != c.Home {
		ports = append(ports, c.Home)
	}
	var listeners []net.Listener
	for _, port := range ports {
		l, e := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if e != nil {
			log.Fatal(e)
		}
		listeners = append(listeners, l)
	}
	for _, l := range listeners {
		go func(l net.Listener) {
			if e := serve(l, handler); !errors.Is(e, http.ErrServerClosed) {
				log.Fatal(e)
			}
		}(l)
	}
	if c.LanBinding != "" {
		binding, err := netip.ParsePrefix(c.LanBinding)
		if err != nil || !binding.Addr().Is4() || !binding.Addr().IsPrivate() || binding.Bits() < 1 {
			log.Fatal("Invalid private IPv4 LAN binding")
		}
		addr := net.JoinHostPort(binding.Addr().String(), fmt.Sprint(c.Port))
		lan := p.lanHandler(binding)
		// DHCP or Wi-Fi may come up after logon. Keep local management available while waiting.
		for {
			if l, err := net.Listen("tcp4", addr); err == nil {
				if err := serve(l, lan); errors.Is(err, http.ErrServerClosed) {
					return
				}
			}
			time.Sleep(10 * time.Second)
		}
	}
	select {}
}
