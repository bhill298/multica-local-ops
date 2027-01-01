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
	var body struct{ Action, Provider, Name, Model, Key string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil ||
		!((body.Action == "create" && (body.Provider == "anthropic" || body.Provider == "openrouter")) ||
			((body.Action == "start" || body.Action == "stop") && body.Provider == "openrouter" && body.Key == "")) {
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

	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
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
			10: "Check the agent name, model ID and provider key prefix.",
			11: "An agent already has this name. Check the daily workspace.",
			12: "An existing manual worker uses the OpenRouter name. Check its configuration from Windows.",
			13: "Worker enrollment failed. Check the daily dashboard login and Multica token settings.",
			14: "The selected worker is offline. Check installation status and retry.",
			15: "Multica could not create the agent. Check the daily workspace and model ID before retrying.",
			16: "Could not stop OpenRouter. Finish active runs and check the worker status.",
			17: "OpenRouter is not provisioned. Choose Create or start worker first.",
			18: "Multica rate-limited the daily sign-in. Wait a minute, then start the worker again.",
		}
		if msg := messages[exit.ExitCode()]; msg != "" {
			http.Error(w, msg, 409)
			return
		}
	}
	http.Error(w, "Check the VM, portal helpers and daily workspace before retrying.", 502)
}
