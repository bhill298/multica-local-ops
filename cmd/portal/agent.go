package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"time"
)

// Keep credentials and command output out of the shared job history. Only
// the fixed helper's exit status crosses back into the browser.
func (p *portal) agentRequest(w http.ResponseWriter, r *http.Request) {
	var body struct{ Action, Provider, Name, Model, Key, Worker, Harness, Endpoint string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body) != nil {
		http.Error(w, "Invalid worker request.", 400)
		return
	}
	extra := body.Provider == "openrouter" || (body.Provider == "custom" &&
		(body.Harness == "opencode" || body.Harness == "claude") && body.Worker != "")
	create := body.Action == "create" && (body.Provider == "anthropic" || extra)
	control := (body.Action == "start" || body.Action == "stop") && extra && body.Key == ""
	if !create && !control {
		http.Error(w, "Invalid worker request.", 400)
		return
	}
	p.mu.Lock()
	if p.provisioning || p.loginActive() || p.last.Running {
		p.mu.Unlock()
		http.Error(w, "Finish the current operation first.", 409)
		return
	}
	p.provisioning = true
	p.mu.Unlock()
	defer func() {
		p.mu.Lock()
		p.provisioning = false
		p.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	cmd, err := p.guestSSH(ctx, nil, "sudo -n python3 -B /opt/multica-local/hyperv/portal-agent.py")
	if err == nil {
		data, _ := json.Marshal(body)
		cmd.Stdin = bytes.NewReader(data)
		err = cmd.Run()
	}
	if err == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		messages := map[int]string{
			10: "Check the worker name, agent name, model ID and API key.",
			11: "An agent already has this name. Check the daily workspace.",
			12: "That worker uses another harness or was created manually. Choose its original harness or another name.",
			13: "Worker enrollment failed. Check the daily dashboard login and Multica token settings.",
			14: "The selected worker is offline. Check installation status and retry.",
			15: "Multica could not create the agent. Check the daily workspace and model ID before retrying.",
			16: "Could not stop the worker. Finish active runs and check its status.",
			17: "Choose Create or start worker first.",
			18: "Multica rate-limited the daily sign-in. Wait a minute, then start the worker again.",
			19: "Enter an API base URL without credentials, query or fragment. API keys require HTTPS.",
			20: "Could not build OpenCode. Check Ubuntu disk space and access to the npm registry, then retry.",
			21: "Claude Code requires a bearer token. Use OpenCode for a server with unauthenticated Chat Completions.",
		}
		if msg := messages[exit.ExitCode()]; msg != "" {
			http.Error(w, msg, 409)
			return
		}
	}
	http.Error(w, "Check the VM, portal helpers and daily workspace before retrying.", 502)
}
