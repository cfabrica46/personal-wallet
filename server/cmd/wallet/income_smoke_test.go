package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercises the actual executable over loopback without a frontend or owner DB.
func TestIncomeBackendExecutableRestart(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "wallet")
	build := exec.Command("go", "build", "-o", binary, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	db := filepath.Join(dir, "synthetic.db")
	var process *exec.Cmd
	var base string
	stop := func() {
		t.Helper()
		if process == nil {
			return
		}
		p := process
		process = nil
		if err := p.Process.Signal(os.Interrupt); err != nil {
			t.Error(err)
		}
		done := make(chan error, 1)
		go func() { done <- p.Wait() }()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(10 * time.Second):
			p.Process.Kill()
			<-done
			t.Error("shutdown timeout")
		}
	}
	defer stop()
	start := func() {
		t.Helper()
		process = exec.Command(binary, "-db", db, "-addr", "127.0.0.1:0", "-dev", "-static", filepath.Join(dir, "no-frontend"))
		stdout, err := process.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		log, err := os.CreateTemp(dir, "backend-*.log")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { log.Close() })
		process.Stderr = log
		if err := process.Start(); err != nil {
			t.Fatal(err)
		}
		scanner := bufio.NewScanner(stdout)
		if !scanner.Scan() {
			t.Fatal("backend did not announce startup")
		}
		line := scanner.Text()
		_, base, _ = strings.Cut(line, ": ")
		if !strings.HasPrefix(base, "http://127.0.0.1:") {
			t.Fatal("unexpected startup", line)
		}
	}
	client := &http.Client{Timeout: 10 * time.Second}
	call := func(method, path, key string, body any, alias bool, status int) map[string]any {
		t.Helper()
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		url := base + path
		if alias {
			url = strings.Replace(url, "127.0.0.1", "localhost", 1)
		}
		req, err := http.NewRequest(method, url, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		if method != "GET" {
			req.Header.Set("Origin", strings.TrimSuffix(url, path))
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != status {
			t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, raw)
		}
		var result map[string]any
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	start()
	call("PUT", "/api/settings", "setup", map[string]any{"timezone": "UTC"}, false, 200)
	a := call("POST", "/api/accounts", "account", map[string]any{"name": "Caja smoke demo", "currency": "PEN", "kind": "cash", "liquidity": "liquid", "opening": map[string]string{"amount_minor": "0", "effective_date": "2026-01-01"}}, true, 201)["account_id"].(string)
	p := call("POST", "/api/plans", "plan", map[string]string{"kind": "expected_income", "currency": "PEN", "description": "Cobro smoke demo", "amount_minor": "10000", "date": "2026-01-02", "account_id": a}, false, 201)["id"].(string)
	collectionBody := map[string]any{"version_id": p, "account_id": a, "movement": map[string]string{"kind": "income", "currency": "PEN", "amount_minor": "10000", "effective_date": "2026-01-02"}}
	col := call("POST", "/api/plans/"+p+"/collections", "collect", collectionBody, true, 201)
	event := col["event_id"].(string)
	f := call("POST", "/api/funds", "fund", map[string]string{"name": "Fondo smoke demo", "currency": "PEN", "purpose": "saving"}, false, 201)["fund_id"].(string)
	call("POST", "/api/income-rules", "rule", map[string]any{"name": "Reserva smoke demo", "currency": "PEN", "fund_id": f, "kind": "percent", "percent_bp": 3000, "priority": 1, "effective_from": "2026-01-01", "enabled": true}, true, 201)
	preview := call("POST", "/api/incomes/"+event+"/preview", "", map[string]any{}, false, 200)
	if preview["unassigned_minor"] != "7000" || preview["executable"] != true {
		t.Fatal(preview)
	}
	confirmation := map[string]any{"preview_token": preview["preview_token"]}
	// Discard the successful response, as a client with an uncertain result would.
	call("POST", "/api/incomes/"+event+"/distribution", "confirm", confirmation, true, 201)
	confirmed := call("POST", "/api/incomes/"+event+"/distribution", "confirm", confirmation, false, 201)["id"].(string)
	before := call("GET", "/api/distributions/"+confirmed, "", nil, true, 200)
	wallet := call("GET", "/api/wallet/PEN", "", nil, false, 200)
	if wallet["physical_minor"] != "10000" || wallet["unassigned_minor"] != "7000" {
		t.Fatal(wallet)
	}
	stop()
	start()
	replay := call("POST", "/api/plans/"+p+"/collections", "collect", collectionBody, false, 201)
	if replay["event_id"] != event || replay["version_id"] != col["version_id"] {
		t.Fatal(replay)
	}
	if got := call("POST", "/api/incomes/"+event+"/distribution", "confirm", confirmation, true, 201)["id"]; got != confirmed {
		t.Fatal(got)
	}
	after := call("GET", "/api/distributions/"+confirmed, "", nil, false, 200)
	b, _ := json.Marshal(before)
	c, _ := json.Marshal(after)
	if string(b) != string(c) {
		t.Fatal("snapshot changed on restart")
	}
}
