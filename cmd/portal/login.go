package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"time"
)

type providerLogin struct {
	Provider string `json:"provider"`
	URL      string `json:"url,omitempty"`
	Code     string `json:"code,omitempty"`
	State    string `json:"state"`
	owner    string
	input    io.WriteCloser
	cancel   context.CancelFunc
}

var signInHosts = map[string][]string{
	"codex":  {"auth.openai.com"},
	"claude": {"claude.com", "claude.ai"},
	"agy":    {"accounts.google.com"},
}
var codePattern = regexp.MustCompile(`^[A-Za-z0-9._~+/#%=-]+$`)

func validChallenge(provider, link string) bool {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return false
	}
	for _, host := range signInHosts[provider] {
		if u.Host == host {
			return true
		}
	}
	return false
}

// The shared status feed never carries device codes, links or CLI output.
// Caller holds p.mu.
func (p *portal) loginActive() bool {
	return p.login != nil && p.login.State != "failed" && p.login.State != "complete"
}

func (p *portal) loginRequest(w http.ResponseWriter, r *http.Request) {
	var body struct{ Action, Provider, Code string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
		http.Error(w, "Invalid sign-in request.", 400)
		return
	}
	token := r.Header.Get("X-Management-Session")
	p.mu.Lock()
	defer p.mu.Unlock()
	current := p.login
	if current != nil && current.owner != token {
		current.cancel()
		p.login = nil
		current = nil
	}
	switch body.Action {
	case "start":
		if _, ok := signInHosts[body.Provider]; !ok {
			http.Error(w, "Unknown provider.", 400)
			return
		}
		if current != nil || p.provisioning || (p.last.Running && p.last.Action != "status" && p.last.Action != "check") {
			http.Error(w, "Finish the current operation first.", 409)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		current = &providerLogin{Provider: body.Provider, State: "starting", owner: token, cancel: cancel}
		p.login = current
		go p.runLogin(ctx, current)
	case "cancel":
		if current != nil {
			current.cancel()
			p.login = nil
		}
		w.WriteHeader(204)
		return
	case "submit":
		if current == nil || current.State != "waiting" || current.Provider == "codex" || len(body.Code) > 2048 || !codePattern.MatchString(body.Code) {
			http.Error(w, "Check the authorization code and try again.", 400)
			return
		}
		if _, err := io.WriteString(current.input, body.Code+"\n"); err != nil {
			http.Error(w, "Sign-in ended. Start again.", 409)
			return
		}
		current.State = "finishing"
		current.URL = ""
	case "poll":
		if current == nil {
			http.Error(w, "Sign-in ended. Start again.", 409)
			return
		}
	default:
		http.Error(w, "Invalid sign-in action.", 400)
		return
	}
	send(w, current)
	if current.State == "complete" || current.State == "failed" {
		p.login = nil
	}
}

func (p *portal) runLogin(ctx context.Context, login *providerLogin) {
	defer login.cancel()
	// A phone can lose connectivity or suspend the tab during sign-in.
	// Enforce revocation and session expiry independently of browser polling.
	go func() {
		tick := time.NewTicker(2 * time.Second)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if !p.access.valid(login.owner) {
					login.cancel()
					return
				}
			}
		}
	}()
	success := false
	defer func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		login.URL, login.Code = "", ""
		login.State = "failed"
		if success {
			login.State = "complete"
		}
	}()
	cmd, err := p.guestSSH(ctx, nil, "sudo -n -H -u multica-vm-admin python3 -B -u /opt/multica-local/hyperv/portal-login.py "+login.Provider)
	if err != nil {
		return
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	defer out.Close()
	if cmd.Start() != nil {
		return
	}
	var challenge struct{ URL, Code string }
	if json.NewDecoder(io.LimitReader(out, 8192)).Decode(&challenge) != nil || !validChallenge(login.Provider, challenge.URL) {
		login.cancel()
		cmd.Wait()
		return
	}
	p.mu.Lock()
	login.input, login.URL, login.Code, login.State = in, challenge.URL, challenge.Code, "waiting"
	p.mu.Unlock()
	success = cmd.Wait() == nil
}
