package main

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"sync"
	"time"
)

type managementAccess struct {
	mu             sync.Mutex
	path           string
	session        string
	revision       [32]byte
	expires, retry time.Time
	failures       int
}

func (a *managementAccess) valid(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.session == "" || time.Now().After(a.expires) || subtle.ConstantTimeCompare([]byte(token), []byte(a.session)) != 1 {
		return false
	}
	record, err := os.ReadFile(a.path)
	return err == nil && sha256.Sum256(record) == a.revision
}

func (a *managementAccess) unlock(w http.ResponseWriter, r *http.Request) {
	var input struct{ Password string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&input) != nil || input.Password == "" {
		http.Error(w, "Enter your management password.", 400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if time.Now().Before(a.retry) {
		http.Error(w, "Too many attempts. Wait a minute and try again.", 429)
		return
	}
	raw, err := os.ReadFile(a.path)
	var record struct{ Salt, Hash []byte }
	if err != nil || json.Unmarshal(raw, &record) != nil || len(record.Salt) != 32 || len(record.Hash) != 32 {
		http.Error(w, "Set the password on Windows with ./hyperv/Set-ManagementPassword.ps1 first.", 403)
		return
	}
	hash, err := pbkdf2.Key(sha256.New, input.Password, record.Salt, 600000, 32)
	if err != nil || subtle.ConstantTimeCompare(hash, record.Hash) != 1 {
		a.failures++
		if a.failures >= 5 {
			a.retry = time.Now().Add(time.Minute)
			a.failures = 0
		}
		http.Error(w, "Incorrect management password.", 403)
		return
	}
	a.failures = 0
	var random [32]byte
	rand.Read(random[:])
	a.session = hex.EncodeToString(random[:])
	a.revision = sha256.Sum256(raw)
	a.expires = time.Now().Add(15 * time.Minute)
	send(w, map[string]string{"session": a.session})
}

func (a *managementAccess) lock(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if token == a.session {
		a.session = ""
	}
}
