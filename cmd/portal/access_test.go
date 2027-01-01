package main

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/json"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRemoteManagement(t *testing.T) {
	p := portal{cfg: config{Prefix: "multica", Port: 8443, CertificateFile: "cert.pem"}}
	p.access.path = filepath.Join(t.TempDir(), "password.json")
	handler := p.lanHandler(netip.MustParsePrefix("192.168.4.10/24"))
	const origin = "https://multica.lan:8443"
	post := func(path, body, session string, want int) string {
		t.Helper()
		r := httptest.NewRequest("POST", origin+path, strings.NewReader(body))
		r.RemoteAddr = "192.168.4.2:43434"
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Management-Session", session)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s: expected %d, got %d", path, want, w.Code)
		}
		return w.Body.String()
	}
	const input = `{"password":"test only 123456"}`
	post("/api/unlock", input, "", 403)
	for _, name := range []string{"start", "stop", "restart", "install", "boot-on", "boot-off"} {
		post("/api/action", `{"action":"`+name+`"}`, "", 401)
	}
	post("/api/provider", `{"action":"poll"}`, "invalid", 401)
	const agent = `{"action":"create","provider":"anthropic","key":"synthetic-key"}`
	post("/api/agent", agent, "", 401)
	salt := make([]byte, 32)
	hash, err := pbkdf2.Key(sha256.New, "test only 123456", salt, 600000, 32)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string][]byte{"salt": salt, "hash": hash})
	if err := os.WriteFile(p.access.path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	post("/api/unlock", `{"password":"wrong"}`, "", 403)
	unlock := func() string {
		var s struct{ Session string }
		if json.Unmarshal([]byte(post("/api/unlock", input, "", 200)), &s) != nil || len(s.Session) != 64 {
			t.Fatal("missing session")
		}
		return s.Session
	}
	token := unlock()
	post("/api/agent", `{"action":"start","provider":"admin"}`, token, 400)
	post("/api/agent", `{"action":"remove","provider":"openrouter"}`, token, 400)
	post("/api/agent", `{"action":"start","provider":"custom","worker":"ai","harness":"shell"}`, token, 400)
	post("/api/agent", `{"action":"start","provider":"custom","harness":"opencode"}`, token, 400)
	post("/api/agent", `{"action":"start","provider":"custom","worker":"ai","harness":"opencode","key":"dummy"}`, token, 400)
	p.provisioning = true
	post("/api/provider", `{"action":"start","provider":"claude"}`, token, 409)
	post("/api/action", `{"action":"restart"}`, token, 409)
	post("/api/agent", agent, token, 409)
	p.provisioning = false
	t.Setenv("ProgramFiles", t.TempDir())
	if strings.Contains(post("/api/agent", agent, token, 502), "synthetic-key") || p.provisioning || p.last != (job{}) {
		t.Fatal("failed creation must release lock and keep secrets out of jobs and errors")
	}
	post("/api/provider", `{"action":"start","provider":"other"}`, token, 400)
	post("/api/lock", "{}", token, 204)
	post("/api/provider", `{"action":"poll"}`, token, 401)
	token = unlock()
	p.access.expires = time.Now().Add(-time.Minute)
	post("/api/agent", agent, token, 401)
	post("/api/provider", `{"action":"poll"}`, token, 401)
	token = unlock()
	if err := os.Remove(p.access.path); err != nil {
		t.Fatal(err)
	}
	post("/api/action", `{"action":"restart"}`, token, 401)
}

func TestLoginDestinations(t *testing.T) {
	for _, link := range []string{"https://claude.com.example.org", "https://claude.com@example.org", "http://claude.com", "https://claude.com:123"} {
		if validChallenge("claude", link) {
			t.Fatal(link)
		}
	}
	if !validChallenge("codex", "https://auth.openai.com/codex/device") {
		t.Fatal("missing device login")
	}
}
