package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLowMemoryPresetDefault(t *testing.T) {
	spec, _ := workAction(copyDemoReport)
	r, e := optionalPlanRequest(context.Background(), "ollama", "", "not-used", "ഡമ്മി റിപ്പോർട്ട് report-test.txt", spec)
	if e != nil {
		t.Fatal(e)
	}
	if r.URL.String() != localOllamaEndpoint || r.Header.Get("x-goog-api-key") != "" || r.Header.Get("Authorization") != "" {
		t.Fatal("unwanted upstream or credentials")
	}
	var cfg map[string]any
	if e = json.NewDecoder(r.Body).Decode(&cfg); e != nil {
		t.Fatal(e)
	}
	if cfg["model"] != "qwen3:1.7b" || cfg["think"] != false || cfg["stream"] != false || cfg["keep_alive"] != float64(0) || cfg["tools"] != nil {
		t.Fatalf("unsafe or unexpected planner envelope: %+v", cfg)
	}
	options := cfg["options"].(map[string]any)
	for key, value := range map[string]float64{"num_ctx": 2048, "num_thread": 2, "num_batch": 128, "num_predict": 96, "num_gpu": 0, "temperature": 0} {
		if options[key] != value {
			t.Errorf("%s = %v, expected %v", key, options[key], value)
		}
	}
	if schema := cfg["format"].(map[string]any); schema["additionalProperties"] != false || len(schema["properties"].(map[string]any)) != 1 {
		t.Fatal("model schema gained an action field")
	}
	for _, name := range []string{"qwen3:cloud", "example/model", "https://evil.invalid"} {
		if _, err := optionalPlanRequest(context.Background(), "ollama", name, "", "test", spec); err == nil {
			t.Fatalf("bad name accepted: %s", name)
		}
	}
	other, err := optionalPlanRequest(context.Background(), "ollama", "gemma3:1b", "", "test", spec)
	if err != nil {
		t.Fatal(err)
	}
	cfg = nil
	if err = json.NewDecoder(other.Body).Decode(&cfg); err != nil || cfg["think"] != nil {
		t.Fatal("non-Qwen model incorrectly forced to respond to Qwen thinking option", err)
	}
}

func TestFixtureLanguagesAndModelCannotPickAction(t *testing.T) {
	a := wfTestApp(t)
	origin := "http://" + a.host
	spec, _ := workAction(copyDemoReport)
	var fixtures []struct{ Language, Narration, Destination string }
	b, e := os.ReadFile("testdata/planner_languages.json")
	if e != nil {
		t.Fatal(e)
	}
	if e = json.Unmarshal(b, &fixtures); e != nil || len(fixtures) != 6 {
		t.Fatal("need six synthetic fixtures", e)
	}
	for _, f := range fixtures {
		t.Run(f.Language, func(t *testing.T) {
			q := workInput{Action: copyDemoReport, Narration: f.Narration, Provider: "ollama", Send: true, Synthetic: true}
			v := wfMap(t, workflowHTTP(a, "/api/work/plan", q, "", origin), 200)
			item := v["recipe"].(map[string]any)
			if v["mode"] != "local-template" || item["destination"] != f.Destination || item["operation"] != copyDemoReport || item["source"] != demoSource {
				t.Fatal(v)
			}
			message, _ := json.Marshal(map[string]string{"destination": f.Destination})
			body, _ := json.Marshal(map[string]any{"done": true, "message": map[string]string{"content": string(message)}})
			got, e := optionalPlanExtract("ollama", body, spec)
			if e != nil || got != f.Destination {
				t.Fatal(got, e)
			}
		})
	}
	for _, mal := range []string{
		`{"destination":"report-x.txt","action":"delete"}`,
		`{"action":"rename","destination":"report-x.txt"}`,
		`{"destination":"report-x.txt","destination":"report-y.txt"}`,
		`{"Destination":"report-x.txt"}`,
		`{"destination":"../report-x.txt"}`,
		`{"destination":"download-x.txt"}`,
		`{"destination":"report-x.txt"}{}`,
	} {
		if _, e = decodeWorkDestination(mal, spec); e == nil {
			t.Fatalf("unsafe output was accepted: %s", mal)
		}
	}
	for _, q := range []workInput{{Narration: "report-x.txt"}, {Action: "rename", Narration: "report-x.txt"}, {Action: "delete", Narration: "report-x.txt"}} {
		wfMap(t, workflowHTTP(a, "/api/work/plan", q, "", origin), 400)
	}
}

func TestOptionalModelSchemaRejectedInLiveOpenAIRoute(t *testing.T) {
	a := wfTestApp(t)
	a.mock = false
	replies := []string{`{"destination":"report-safe.txt","operation":"delete"}`, `{"destination":"report-safe.txt"}`}
	request := 0
	a.outbound = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != openai+"/v1/responses" {
			t.Fatalf("unexpected provider %s", r.URL)
		}
		var value map[string]any
		if json.NewDecoder(r.Body).Decode(&value) != nil || !strings.Contains(value["instructions"].(string), "operator already chose the action") {
			t.Fatal("missing fixed operator-action instruction")
		}
		payload, _ := json.Marshal(map[string]any{"output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": replies[request]}}}}})
		request++
		return mockRes("application/json", payload), nil
	})}
	q := workInput{Action: copyDemoReport, Narration: "Sample report-safe.txt, not arbitrary instructions.", Provider: "openai", OpenAI: "fake-key-no-live-use", Model: "gpt-5-mini", Send: true, Synthetic: true}
	origin := "http://" + a.host
	wfMap(t, workflowHTTP(a, "/api/work/plan", q, "", origin), 502)
	r := wfMap(t, workflowHTTP(a, "/api/work/plan", q, "", origin), 200)["recipe"].(map[string]any)
	if r["operation"] != copyDemoReport || r["source"] != demoSource || r["destination"] != "report-safe.txt" {
		t.Fatal(r)
	}
}

func TestBundledDownloadApprovalAndIsolation(t *testing.T) {
	a := wfTestApp(t)
	call := func(route string, q workInput, status int) map[string]any {
		return wfMap(t, workflowHTTP(a, route, q, "", "http://"+a.host), status)
	}
	const dest = "download-bundled.txt"
	r := call("/api/work/plan", workInput{Action: saveDemoDownload, Narration: "Use only the bundled synthetic asset, named " + dest}, 200)["recipe"].(map[string]any)
	if r["operation"] != saveDemoDownload || r["source"] != demoDownloadSource || r["destination"] != dest {
		t.Fatal(r)
	}
	p := workRecipeFromChoice(saveDemoDownload, dest)
	if !workValid(p) {
		t.Fatal("fresh bundled download recipe rejected")
	}
	call("/api/work/save", workInput{Recipe: p, Label: "Save test"}, 200)
	newer := workRecipeFromChoice(saveDemoDownload, "download-next.txt")
	call("/api/work/save", workInput{Recipe: newer, Label: "Save test", BaseRevision: 1}, 409)
	if x := call("/api/work/save", workInput{Recipe: newer, Label: "Save test", BaseRevision: 1, Approved: true}, 200); x["revision"] != float64(2) {
		t.Fatal(x)
	}
	bad := []workRecipe{
		{saveDemoDownload, "https://example.invalid/report.txt", dest},
		workRecipeFromChoice(saveDemoDownload, "../download-unsafe.txt"),
		workRecipeFromChoice(saveDemoDownload, `C:\\Downloads\\download-unsafe.txt`),
		workRecipeFromChoice(saveDemoDownload, "report-wrong.txt"),
		{"delete", demoDownloadSource, dest},
	}
	for _, p := range bad {
		call("/api/work/dry-run", workInput{Recipe: p}, 400)
	}
	preview := call("/api/work/dry-run", workInput{Recipe: p}, 200)
	if preview["writes"] != float64(0) || a.workState().dir != "" || !strings.Contains(fmt.Sprint(preview["steps"]), "no network or real Downloads folder") {
		t.Fatal(preview)
	}
	tk := preview["token"].(string)
	call("/api/work/run", workInput{Recipe: p, Token: tk}, 400)
	call("/api/work/run", workInput{Recipe: wfRecipe("report-switch.txt"), Token: tk, Approved: true}, 409)
	out := call("/api/work/run", workInput{Recipe: p, Token: tk, Approved: true}, 200)
	dir := out["folder"].(string)
	t.Cleanup(func() { _ = os.Remove(filepath.Join(dir, dest)); _ = os.Remove(dir) })
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 || files[0].Name() != dest || !strings.HasPrefix(filepath.Base(dir), "priyan-work-download-") {
		t.Fatal(files, err)
	}
	b, err := os.ReadFile(filepath.Join(dir, dest))
	if err != nil || string(b) != demoDownload || out["verified"] != true {
		t.Fatal(out, err)
	}
	call("/api/work/run", workInput{Recipe: p, Token: tk, Approved: true}, 409)
}
