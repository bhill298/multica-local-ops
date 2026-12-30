package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

func (p *portal) guestSSH(ctx context.Context, options []string, command ...string) (*exec.Cmd, error) {
	var state struct{ Address string }
	b, err := os.ReadFile(filepath.Join(os.Getenv("ProgramFiles"), "MulticaVM", p.cfg.Name, "vm.json"))
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &state); err != nil {
		return nil, err
	}
	if _, err := netip.ParseAddr(state.Address); err != nil {
		return nil, errors.New("invalid guest address")
	}
	dir := filepath.Dir(p.cfg.Directory)
	args := []string{
		"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=5", "-o", "IdentitiesOnly=yes",
		"-o", "StrictHostKeyChecking=yes", "-o", "HostKeyAlias=" + p.cfg.Name,
		"-o", fmt.Sprintf("UserKnownHostsFile=\"%s\"", filepath.ToSlash(filepath.Join(dir, "known_hosts"))), "-i", filepath.Join(dir, "keys", "operator"),
	}
	args = append(args, options...)
	args = append(args, "multicaops@"+state.Address)
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe"), append(args, command...)...)
	hide(cmd)
	return cmd, nil
}

// TLS installations use SSH stdio forwarding so neither dashboard needs a
// plaintext listening port on Windows. The HTTP transport reuses connections.
func (p *portal) guestTransport(port int) *http.Transport {
	return &http.Transport{IdleConnTimeout: 90 * time.Second, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cmd, err := p.guestSSH(context.Background(), []string{"-W", fmt.Sprintf("127.0.0.1:%d", port)})
		if err != nil {
			return nil, err
		}
		in, err := cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			in.Close()
			return nil, err
		}
		if err := cmd.Start(); err != nil {
			in.Close()
			out.Close()
			return nil, err
		}
		client, tunnel := net.Pipe()
		go func() {
			io.Copy(in, tunnel)
			in.Close()
			cmd.Process.Kill()
		}()
		go func() {
			io.Copy(tunnel, out)
			tunnel.Close()
			cmd.Wait()
		}()
		return client, nil
	}}
}
