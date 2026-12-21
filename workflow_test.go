package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func wfTestApp(t *testing.T) *app {
	return &app{host: "127.0.0.1:6578", nonce: "test-local-session", profilePath: filepath.Join(t.TempDir(), "voices.json"), mock: true}
}
func workflowHTTP(a *app, path string, v any, auth, origin string) *httptest.ResponseRecorder {
	method := "POST"
	if v == nil {
		method = "GET"
	}
	b, _ := json.Marshal(v)
	req := httptest.NewRequest(method, "http://"+a.host+path, bytes.NewReader(b))
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	req.Header.Set("Content-Type", "application/json")
	if auth != "" {
		req.Header.Set("Authorization", "Bearer "+auth)
	} else {
		req.Header.Set("X-Priyan-Session", a.nonce)
	}
	rr := httptest.NewRecorder()
	a.ServeHTTP(rr, req)
	return rr
}
func wfMap(t *testing.T, r *httptest.ResponseRecorder, code int) map[string]any {
	t.Helper()
	if r.Code != code {
		t.Fatalf("want %d got %d: %s", code, r.Code, r.Body.String())
	}
	v := map[string]any{}
	if e := json.Unmarshal(r.Body.Bytes(), &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func TestWorkLocalApprovalAndVersioning(t *testing.T) {
	a := wfTestApp(t)
	origin := "http://" + a.host
	call := func(path string, q workInput, n int) map[string]any {
		return wfMap(t, workflowHTTP(a, path, q, "", origin), n)
	}
	if r := workflowHTTP(a, "/work", nil, "", ""); r.Code != 200 || !bytes.Contains(r.Body.Bytes(), []byte(a.nonce)) {
		t.Fatal("missing real workflow UI")
	}
	plan := call("/api/work/plan", workInput{Action: copyDemoReport, Narration: "ഡമ്മി റിപ്പോർട്ട് report-monday.txt എന്ന പേരിൽ കോപ്പി ചെയ്യുക.", Send: true}, 200)
	if plan["mode"] != "local-template" {
		t.Fatal("no-network demo invoked model")
	}
	p := wfRecipe("report-monday.txt")
	rev := call("/api/work/save", workInput{Recipe: p, Label: "റിപ്പോർട്ട്"}, 200)
	if rev["revision"] != float64(1) {
		t.Fatal(rev)
	}
	p2 := wfRecipe("report-tuesday.txt")
	call("/api/work/save", workInput{Recipe: p2, Label: "റിപ്പോർട്ട്", BaseRevision: 1}, 409)
	rev = call("/api/work/save", workInput{Recipe: p2, Label: "റിപ്പോർട്ട്", BaseRevision: 1, Approved: true}, 200)
	if rev["revision"] != float64(2) {
		t.Fatal(rev)
	}
	versions := call("/api/work/state", workInput{}, 200)["skills"].([]any)
	if len(versions) != 2 {
		t.Fatal(versions)
	}
	call("/api/work/dry-run", workInput{Recipe: wfRecipe("../report-bad.txt")}, 400)
	call("/api/work/dry-run", workInput{Recipe: wfRecipe("report-file.txt/../report-bad.txt")}, 400)
	call("/api/work/run", workInput{Recipe: p, Approved: true}, 409)
	r := call("/api/work/dry-run", workInput{Recipe: p}, 200)
	tok := r["token"].(string)
	if r["writes"] != float64(0) || a.workState().dir != "" {
		t.Fatal("dry run wrote demo files")
	}
	call("/api/work/run", workInput{Recipe: p2, Token: tok, Approved: true}, 409)
	call("/api/work/run", workInput{Recipe: p, Token: tok}, 400)
	done := call("/api/work/run", workInput{Recipe: p, Token: tok, Approved: true}, 200)
	dir := done["folder"].(string)
	t.Cleanup(func() {
		_ = os.Remove(filepath.Join(dir, p.Destination))
		_ = os.Remove(filepath.Join(dir, demoSource))
		_ = os.Remove(dir)
	})
	b, e := os.ReadFile(filepath.Join(dir, p.Destination))
	if e != nil || string(b) != demoReport {
		t.Fatalf("wrong output: %v", e)
	}
	call("/api/work/run", workInput{Recipe: p, Token: tok, Approved: true}, 409)
}
func TestWorkBridgeScopeAndPairingBoundary(t *testing.T) {
	a := wfTestApp(t)
	origin := "http://" + a.host
	wfMap(t, workflowHTTP(a, "/api/work/bridge-enable", workInput{Approved: true}, "", "https://other.invalid"), 403)
	state := wfMap(t, workflowHTTP(a, "/api/work/bridge-enable", workInput{Approved: true}, "", origin), 200)
	tok := state["token"].(string)
	p := wfRecipe("report-chatbot.txt")
	call := func(path string, q workInput, n int) map[string]any {
		return wfMap(t, workflowHTTP(a, path, q, "", origin), n)
	}
	wfMap(t, workflowHTTP(a, "/api/work/bridge", p, tok, "https://not-local.invalid"), 403)
	wfMap(t, workflowHTTP(a, "/api/work/bridge", p, "wrong", ""), 403)
	wfMap(t, workflowHTTP(a, "/api/work/run", workInput{Recipe: p, Approved: true}, tok, ""), 403)
	q := wfMap(t, workflowHTTP(a, "/api/work/bridge", p, tok, ""), 202)
	id := q["id"].(string)
	status := fmt.Sprintf("/api/work/bridge?id=%s", id)
	wfMap(t, workflowHTTP(a, status, nil, tok, ""), 200)
	if a.workState().dir != "" {
		t.Fatal("bridge queued request but ran filesystem")
	}
	ticket := call("/api/work/dry-run", workInput{Recipe: p, RequestID: id}, 200)["token"].(string)
	done := call("/api/work/run", workInput{Recipe: p, RequestID: id, Token: ticket, Approved: true}, 200)
	dir := done["folder"].(string)
	t.Cleanup(func() {
		_ = os.Remove(filepath.Join(dir, p.Destination))
		_ = os.Remove(filepath.Join(dir, demoSource))
		_ = os.Remove(dir)
	})
	doneStatus := wfMap(t, workflowHTTP(a, status, nil, tok, ""), 200)
	if doneStatus["status"] != "completed_locally" || doneStatus["folder"] != nil {
		t.Fatal(doneStatus)
	}
	call("/api/work/bridge-disable", workInput{}, 200)
	wfMap(t, workflowHTTP(a, status, nil, tok, ""), 403)
}
func TestWorkRemoteHostIsNotAccepted(t *testing.T) {
	a := wfTestApp(t)
	rr := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "http://other.invalid/work", nil)
	a.ServeHTTP(rr, r)
	if rr.Code != 403 {
		t.Fatal(rr.Code)
	}
}
