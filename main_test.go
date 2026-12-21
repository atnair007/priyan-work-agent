package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type stub func(*http.Request) (*http.Response, error)

func (f stub) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func mockRes(ct string, b []byte) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{ct}}, Body: io.NopCloser(bytes.NewReader(b))}
}
func testApp(t *testing.T) *app {
	return &app{host: "127.0.0.1:41337", nonce: "test-session", profilePath: filepath.Join(t.TempDir(), "voices.json"), mock: true}
}
func req(a *app, m, path, ct string, b io.Reader) *http.Request {
	r := httptest.NewRequest(m, "http://"+a.host+path, b)
	r.Header.Set("Origin", "http://"+a.host)
	r.Header.Set("X-Priyan-Session", a.nonce)
	r.Header.Set("Content-Type", ct)
	return r
}
func call(a *app, m, path string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	w := httptest.NewRecorder()
	a.ServeHTTP(w, req(a, m, path, "application/json", bytes.NewReader(b)))
	return w
}
func check(t *testing.T, w *httptest.ResponseRecorder, status int, sub string) {
	t.Helper()
	if w.Code != status || !strings.Contains(w.Body.String(), sub) {
		t.Fatalf("status %d want %d match %q; body %.150s", w.Code, status, sub, w.Body.String())
	}
}
func audioReq(a *app, clone, consent bool) *http.Request {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	f, _ := w.CreateFormFile("file", "test.wav")
	_, _ = f.Write(tone())
	_ = w.WriteField("key", "fake-key-for-contract-only")
	if clone {
		_ = w.WriteField("label", "പ്രിയൻ")
		if consent {
			_ = w.WriteField("rights", "yes")
			_ = w.WriteField("upload", "yes")
		}
	}
	_ = w.Close()
	path := "/api/transcribe"
	if clone {
		path = "/api/clone"
	}
	return req(a, "POST", path, w.FormDataContentType(), &b)
}
func TestOfflineApp(t *testing.T) {
	a := testApp(t)
	check(t, call(a, "GET", "/", nil), 200, "പ്രിയൻ വോയ്സ് ഏജന്റ്")
	check(t, call(a, "GET", "/app.js", nil), 200, "MediaRecorder")
	check(t, call(a, "GET", "/api/profiles", nil), 200, "[]")
	list := []profile{}
	for i := 0; i < 10; i++ {
		list = append(list, profile{fmt.Sprintf("പ്രിയൻ %d", i), fmt.Sprintf("demo_voice_%02d", i)})
	}
	check(t, call(a, "POST", "/api/profiles", list), 200, "demo_voice_09")
	a2 := app{host: a.host, nonce: a.nonce, profilePath: a.profilePath, mock: true}
	check(t, call(&a2, "GET", "/api/profiles", nil), 200, "demo_voice_09")
	check(t, call(a, "POST", "/api/profiles", append(list, profile{"extra", "demo_11"})), 400, "At most ten")
	list[0].Label = "Edited"
	check(t, call(a, "POST", "/api/profiles", list[:9]), 200, "Edited")
	b, _ := os.ReadFile(a.profilePath)
	if bytes.Contains(b, []byte("key")) || bytes.Contains(b, []byte("demo_voice_09")) {
		t.Fatal("unexpected profile content")
	}
	check(t, call(a, "POST", "/api/ask", options{Text: "സുഖമാണോ?", Model: "demo"}), 200, "മലയാള")
	audio := call(a, "POST", "/api/speak", options{Text: "സുഖം", Voice: "demo_voice_01", TTS: "eleven_v4"})
	check(t, audio, 200, "RIFF")
	if audio.Header().Get("Content-Type") != "audio/wav" {
		t.Fatal(audio.Header())
	}
	check(t, call(a, "POST", "/api/my-voices", options{}), 200, "demo_existing_voice01")
	for _, x := range []struct {
		clone, consent bool
		status         int
		sub            string
	}{{false, false, 200, "മൈക്രോഫോൺ"}, {true, false, 400, "Confirm voice rights"}, {true, true, 200, "demo_voice_slot_01"}} {
		w := httptest.NewRecorder()
		a.ServeHTTP(w, audioReq(a, x.clone, x.consent))
		check(t, w, x.status, x.sub)
	}
}

func TestAccessBoundary(t *testing.T) {
	a := testApp(t)
	b := []byte("{}")
	for _, tc := range []struct{ header, val, host string }{{"Origin", "http://external.test", ""}, {"X-Priyan-Session", "bad", ""}, {"Sec-Fetch-Site", "cross-site", ""}, {"Origin", "http://127.0.0.1:41337", "evil.test"}} {
		r := req(a, "POST", "/api/ask", "application/json", bytes.NewReader(b))
		r.Header.Set(tc.header, tc.val)
		if tc.host != "" {
			r.Host = tc.host
		}
		w := httptest.NewRecorder()
		a.ServeHTTP(w, r)
		if w.Code != 403 {
			t.Fatalf("%+v allowed", tc)
		}
	}
}
func TestProviderContracts(t *testing.T) {
	a := testApp(t)
	a.mock = false
	count := 0
	a.outbound = &http.Client{Transport: stub(func(r *http.Request) (*http.Response, error) {
		count++
		defer func() {
			if r.Body != nil {
				r.Body.Close()
			}
		}()
		switch r.URL.Host + r.URL.Path {
		case "api.openai.com/v1/responses":
			if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer fake-key-for-contract-only" {
				t.Fatal("bad OpenAI auth or method")
			}
			var x struct {
				Store *bool
				Input []turn
			}
			if json.NewDecoder(r.Body).Decode(&x) != nil || x.Store == nil || *x.Store || len(x.Input) != 1 || x.Input[0].Content != "അഭി" {
				t.Fatalf("bad responses payload %+v", x)
			}
			return mockRes("application/json", []byte(`{"output":[{"type":"message","content":[{"type":"output_text","text":"മലയാളം"}]}]}`)), nil
		case "api.openai.com/v1/audio/transcriptions", "api.elevenlabs.io/v1/voices/add":
			m, e := r.MultipartReader()
			if e != nil {
				t.Fatal(e)
			}
			seen := map[string][]byte{}
			for {
				p, e := m.NextPart()
				if e == io.EOF {
					break
				}
				if e != nil {
					t.Fatal(e)
				}
				seen[p.FormName()], e = io.ReadAll(p)
				if e != nil {
					t.Fatal(e)
				}
			}
			if r.URL.Host == "api.openai.com" {
				if !bytes.HasPrefix(seen["file"], []byte("RIFF")) || string(seen["model"]) != "gpt-transcribe" || r.Header.Get("Authorization") != "Bearer fake-key-for-contract-only" {
					t.Fatal("wrong transcribe contract")
				}
				return mockRes("application/json", []byte(`{"text":"സംഭാഷണം"}`)), nil
			}
			if !bytes.HasPrefix(seen["files"], []byte("RIFF")) || string(seen["name"]) != "പ്രിയൻ" || r.Header.Get("xi-api-key") != "fake-key-for-contract-only" {
				t.Fatal("wrong clone contract")
			}
			return mockRes("application/json", []byte(`{"voice_id":"test_pending_1","requires_verification":true}`)), nil
		case "api.elevenlabs.io/v1/text-to-speech/demo_voice_01":
			if r.URL.Query().Get("output_format") != "mp3_44100_128" || r.Header.Get("xi-api-key") != "fake-key-for-contract-only" {
				t.Fatal("wrong TTS auth or format")
			}
			var p map[string]string
			if json.NewDecoder(r.Body).Decode(&p) != nil || p["text"] != "മലയാളം" || p["model_id"] != "eleven_v4" {
				t.Fatal("wrong TTS payload")
			}
			return mockRes("audio/mpeg", []byte("ID3-placeholder")), nil
		case "api.elevenlabs.io/v2/voices":
			if r.Method != "GET" || r.URL.Query().Get("voice_type") != "personal" || r.Header.Get("xi-api-key") != "fake-key-for-contract-only" {
				t.Fatal("wrong account voice list")
			}
			return mockRes("application/json", []byte(`{"voices":[{"voice_id":"mine_1","name":"പ്രിയൻ"},{"voice_id":"pending_1","name":"Pending","voice_verification":{"requires_verification":true}}]}`)), nil
		}
		t.Fatal("Unexpected external endpoint")
		return nil, nil
	})}
	key := "fake-key-for-contract-only"
	check(t, call(a, "POST", "/api/ask", options{Text: "അഭി", Model: "demo", OpenAI: key}), 200, "മലയാളം")
	check(t, call(a, "POST", "/api/speak", options{Text: "മലയാളം", TTS: "eleven_v4", Voice: "demo_voice_01", Eleven: key}), 200, "ID3-")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, audioReq(a, false, false))
	check(t, w, 200, "സംഭാഷണം")
	w = httptest.NewRecorder()
	a.ServeHTTP(w, audioReq(a, true, true))
	check(t, w, 200, `"requires_verification":true`)
	w = httptest.NewRecorder()
	a.ServeHTTP(w, audioReq(a, true, false))
	check(t, w, 400, "Confirm voice rights")
	w = call(a, "POST", "/api/my-voices", options{Eleven: key})
	check(t, w, 200, "mine_1")
	if strings.Contains(w.Body.String(), "pending_1") {
		t.Fatal("unverified voice was offered")
	}
	if count != 5 {
		t.Fatal("unexpected upstream request count", count)
	}
}
