package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

//go:embed web/*
var assets embed.FS

const openai = "https://api.openai.com"
const eleven = "https://api.elevenlabs.io"
const maxAudio = 15 * 1024 * 1024

var validVoice = regexp.MustCompile("^[a-zA-Z0-9_-]{5,100}$")
var validModel = regexp.MustCompile("^[a-zA-Z0-9._-]{1,100}$")

type profile struct {
	Label string `json:"label"`
	Voice string `json:"voice"`
}
type turn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type options struct {
	OpenAI  string `json:"openai"`
	Eleven  string `json:"eleven"`
	Model   string `json:"model"`
	TTS     string `json:"tts"`
	Voice   string `json:"voice"`
	Text    string `json:"text"`
	History []turn `json:"history"`
}
type app struct {
	host, nonce, profilePath string
	mock                     bool
	outbound                 *http.Client
	mu                       sync.Mutex
}

func main() {
	mock := flag.Bool("demo", false, "offline demo; never contacts any API")
	noBrowser := flag.Bool("no-browser", false, "print URL without launching the browser")
	flag.Parse()
	cfg, err := os.UserConfigDir()
	if err != nil {
		log.Fatal("Cannot find the user's configuration folder.")
	}
	folder := "PriyanWork"
	if *mock {
		folder = "PriyanWorkDemo"
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		log.Fatal("Could not start the local app.")
	}
	defer l.Close()
	secret := make([]byte, 32)
	if _, err = rand.Read(secret); err != nil {
		log.Fatal("Could not initialize local protection.")
	}
	a := &app{host: l.Addr().String(), nonce: hex.EncodeToString(secret), profilePath: filepath.Join(cfg, folder, "voices.json"), mock: *mock, outbound: &http.Client{Timeout: 95 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	url := "http://" + a.host + "/work"
	fmt.Println("Priyan Work Agent v0.1.1 · " + url)
	if *mock {
		fmt.Println("Offline demo: no API traffic or charges.")
	}
	fmt.Println("Keep this window open. Ctrl+C or close it to quit.")
	if !*noBrowser {
		switch runtime.GOOS {
		case "windows":
			_ = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", url).Start()
		case "darwin":
			_ = exec.Command("open", url).Start()
		default:
			_ = exec.Command("xdg-open", url).Start()
		}
	}
	s := http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 25 * time.Second, WriteTimeout: 105 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	if err = s.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("Local server stopped.")
	}
}
func deny(w http.ResponseWriter, status int, msg string) {
	out(w, status, map[string]string{"error": msg})
}
func out(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Permissions-Policy", "camera=(), geolocation=(), microphone=(self)")
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; connect-src 'self'; media-src blob:; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	if r.Host != a.host {
		deny(w, 403, "Invalid local host.")
		return
	}
	switch r.URL.Path {
	case "/work", "/workflow.js", "/workflow.css", "/screen-record.js":
		a.workAssets(w, r)
		return
	case "/api/work/bridge":
		a.workBridge(w, r)
		return
	case "/", "/app.js", "/style.css":
		if r.Method != "GET" {
			deny(w, 405, "GET only.")
			return
		}
		f, c := "index.html", "text/html; charset=utf-8"
		if r.URL.Path == "/app.js" {
			f, c = "app.js", "text/javascript; charset=utf-8"
		}
		if r.URL.Path == "/style.css" {
			f, c = "style.css", "text/css; charset=utf-8"
		}
		b, _ := assets.ReadFile("web/" + f)
		if f == "index.html" {
			b = bytes.ReplaceAll(b, []byte("APP_NONCE"), []byte(a.nonce))
			m := "live"
			if a.mock {
				m = "demo"
			}
			b = bytes.ReplaceAll(b, []byte("APP_MODE"), []byte(m))
		}
		h.Set("Content-Type", c)
		_, _ = w.Write(b)
		return
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Priyan-Session")), []byte(a.nonce)) != 1 {
		deny(w, 403, "Open this app from its own local window.")
		return
	}
	if r.Method != "POST" && !(r.Method == "GET" && r.URL.Path == "/api/profiles") {
		deny(w, 405, "Method is not available.")
		return
	}
	if r.Method == "POST" && r.Header.Get("Origin") != "http://"+a.host {
		deny(w, 403, "Only this local page may request actions.")
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/work/") {
		a.serveWorkflow(w, r)
		return
	}
	switch r.URL.Path {
	case "/api/profiles":
		a.profiles(w, r)
	case "/api/ask":
		a.ask(w, r)
	case "/api/speak":
		a.speak(w, r)
	case "/api/transcribe":
		a.audioUpload(w, r, false)
	case "/api/clone":
		a.audioUpload(w, r, true)
	case "/api/my-voices":
		a.myVoices(w, r)
	default:
		deny(w, 404, "Not found.")
	}
}
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" {
		deny(w, 415, "Expected a JSON request.")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 96*1024)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if dec.Decode(dst) != nil || dec.Decode(new(any)) != io.EOF {
		deny(w, 400, "Invalid or oversized request.")
		return false
	}
	return true
}
func inRange(s string, max int) bool { n := utf8.RuneCountInString(s); return n > 0 && n <= max }
func goodKey(s string) bool          { return len(s) > 7 && len(s) < 1024 && !strings.ContainsAny(s, "\r\n\t ") }
func (a *app) profiles(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if r.Method == "GET" {
		arr := []profile{}
		b, err := os.ReadFile(a.profilePath)
		if err == nil {
			if json.Unmarshal(b, &arr) != nil {
				deny(w, 500, "Could not read saved voice slots.")
				return
			}
		} else if !os.IsNotExist(err) {
			deny(w, 500, "Could not read saved voice slots.")
			return
		}
		out(w, 200, arr)
		return
	}
	var items []profile
	if !readJSON(w, r, &items) {
		return
	}
	if len(items) > 10 {
		deny(w, 400, "At most ten local voice slots are allowed.")
		return
	}
	seen := map[string]bool{}
	for i, p := range items {
		items[i].Label = strings.TrimSpace(p.Label)
		label := items[i].Label
		if !inRange(label, 50) || !validVoice.MatchString(p.Voice) || seen[strings.ToLower(label)] {
			deny(w, 400, "Use unique labels (1–50 characters) and valid Voice IDs.")
			return
		}
		seen[strings.ToLower(label)] = true
	}
	dir := filepath.Dir(a.profilePath)
	if os.MkdirAll(dir, 0700) != nil {
		deny(w, 500, "Could not create the local profiles directory.")
		return
	}
	f, err := os.CreateTemp(dir, "voices-*.tmp")
	if err != nil {
		deny(w, 500, "Could not save profiles.")
		return
	}
	name := f.Name()
	defer os.Remove(name)
	err = json.NewEncoder(f).Encode(items)
	cem := f.Close()
	if err != nil || cem != nil || os.Rename(name, a.profilePath) != nil {
		deny(w, 500, "Could not save profiles.")
		return
	}
	out(w, 200, items)
}
func (a *app) post(ctx context.Context, u, ct, provider, key string, b io.Reader) (string, []byte, int) {
	method := "POST"
	if b == nil {
		method = "GET"
	}
	req, err := http.NewRequestWithContext(ctx, method, u, b)
	if err != nil {
		return "", nil, 502
	}
	req.Header.Set("Content-Type", ct)
	if provider == "OpenAI" {
		req.Header.Set("Authorization", "Bearer "+key)
	} else {
		req.Header.Set("xi-api-key", key)
	}
	res, err := a.outbound.Do(req)
	if err != nil {
		return "", nil, 502
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return "", nil, res.StatusCode
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 20*1024*1024+1))
	if err != nil || len(body) > 20*1024*1024 {
		return "", nil, 502
	}
	return res.Header.Get("Content-Type"), body, 200
}
func providerErr(w http.ResponseWriter, provider string, status int) {
	m := "request failed. Check your connection and provider status."
	switch status {
	case 400, 422:
		m = "rejected the request. Check the model, voice ID, or file."
	case 401, 403:
		m = "did not authorize this request. Check the key, permissions, or plan."
	case 404:
		m = "could not find the model or voice. Check access and settings."
	case 429:
		m = "rate or usage limit reached. Check billing and try later."
	case 402:
		m = "requires credits or plan access. Check your account."
	}
	deny(w, 502, provider+": "+m)
}
func (a *app) ask(w http.ResponseWriter, r *http.Request) {
	var o options
	if !readJSON(w, r, &o) {
		return
	}
	o.Text = strings.TrimSpace(o.Text)
	if !inRange(o.Text, 4000) || len(o.History) > 12 || !validModel.MatchString(o.Model) {
		deny(w, 400, "Enter a question (up to 4,000 characters) and a valid OpenAI model.")
		return
	}
	for _, t := range o.History {
		if (t.Role != "user" && t.Role != "assistant") || !inRange(t.Content, 5000) {
			deny(w, 400, "Invalid conversation history.")
			return
		}
	}
	if a.mock {
		out(w, 200, map[string]string{"text": "ഇത് ഓഫ്‌ലൈൻ പരീക്ഷണമാണ്. മലയാളത്തിലുള്ള നിന്റെ ചോദ്യം ശരിയായി ലഭിച്ചു."})
		return
	}
	if !goodKey(o.OpenAI) {
		deny(w, 400, "Enter your OpenAI API key locally first.")
		return
	}
	input := append(o.History, turn{Role: "user", Content: o.Text})
	payload, _ := json.Marshal(map[string]any{"model": o.Model, "input": input, "store": false, "max_output_tokens": 600, "instructions": "You are a private AI assistant, not a real person or a clone of their identity. Reply naturally in concise, conversational Malayalam unless requested otherwise. Make replies easy to speak aloud; no tables, unnecessary Markdown, or raw URLs. You cannot operate apps, contact people, or take actions."})
	_, b, s := a.post(r.Context(), openai+"/v1/responses", "application/json", "OpenAI", o.OpenAI, bytes.NewReader(payload))
	if s != 200 {
		providerErr(w, "OpenAI", s)
		return
	}
	var d struct {
		Output []struct {
			Type    string
			Content []struct{ Type, Text string }
		}
	}
	if json.Unmarshal(b, &d) != nil {
		providerErr(w, "OpenAI", 502)
		return
	}
	var parts []string
	for _, m := range d.Output {
		if m.Type == "message" {
			for _, c := range m.Content {
				if c.Type == "output_text" && c.Text != "" {
					parts = append(parts, c.Text)
				}
			}
		}
	}
	reply := strings.TrimSpace(strings.Join(parts, "\n"))
	if reply == "" {
		deny(w, 502, "OpenAI returned no spoken text. Try a shorter question.")
		return
	}
	out(w, 200, map[string]string{"text": reply})
}
func (a *app) speak(w http.ResponseWriter, r *http.Request) {
	var o options
	if !readJSON(w, r, &o) {
		return
	}
	if !validVoice.MatchString(o.Voice) || !inRange(o.Text, 5000) || !validModel.MatchString(o.TTS) {
		deny(w, 400, "Select a voice and use valid text and model settings.")
		return
	}
	if a.mock {
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(tone())
		return
	}
	if !goodKey(o.Eleven) {
		deny(w, 400, "Enter your ElevenLabs API key locally first.")
		return
	}
	p, _ := json.Marshal(map[string]string{"text": o.Text, "model_id": o.TTS})
	ct, b, s := a.post(r.Context(), eleven+"/v1/text-to-speech/"+o.Voice+"?output_format=mp3_44100_128", "application/json", "ElevenLabs", o.Eleven, bytes.NewReader(p))
	if s != 200 {
		providerErr(w, "ElevenLabs", s)
		return
	}
	if !strings.HasPrefix(ct, "audio/") && ct != "application/octet-stream" {
		deny(w, 502, "ElevenLabs did not return audio.")
		return
	}
	w.Header().Set("Content-Type", "audio/mpeg")
	_, _ = w.Write(b)
}
func tone() []byte {
	var b bytes.Buffer
	n := uint32(16000 / 2)
	put := func(v any) { _ = binary.Write(&b, binary.LittleEndian, v) }
	b.WriteString("RIFF")
	put(36 + n*2)
	b.WriteString("WAVEfmt ")
	put(uint32(16))
	put(uint16(1))
	put(uint16(1))
	put(uint32(16000))
	put(uint32(32000))
	put(uint16(2))
	put(uint16(16))
	b.WriteString("data")
	put(n * 2)
	for i := uint32(0); i < n; i++ {
		put(int16(math.Sin(float64(i)*2*math.Pi*523/16000) * 2500 * math.Sin(math.Pi*float64(i)/float64(n))))
	}
	return b.Bytes()
}
func (a *app) audioUpload(w http.ResponseWriter, r *http.Request, clone bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxAudio+128*1024)
	reader, err := r.MultipartReader()
	if err != nil {
		deny(w, 400, "Select a valid audio file.")
		return
	}
	var raw []byte
	var filename string
	fields := map[string]string{}
	for i := 0; ; i++ {
		part, e := reader.NextPart()
		if e == io.EOF {
			break
		}
		if e != nil || i > 7 {
			deny(w, 400, "Invalid or oversized upload.")
			return
		}
		n := part.FormName()
		if part.FileName() != "" {
			ext := strings.ToLower(filepath.Ext(part.FileName()))
			if n != "file" || raw != nil || !strings.Contains("|.wav|.mp3|.m4a|.webm|.mp4|.ogg|.flac|", "|"+ext+"|") {
				deny(w, 400, "Choose one supported audio file.")
				return
			}
			filename = "recording" + ext
			raw, e = io.ReadAll(io.LimitReader(part, maxAudio+1))
			if e != nil || len(raw) == 0 || len(raw) > maxAudio {
				deny(w, 400, "Use an audio file smaller than 15 MiB.")
				return
			}
		} else {
			v, e := io.ReadAll(io.LimitReader(part, 2049))
			if e != nil || len(v) > 2048 {
				deny(w, 400, "Invalid audio form.")
				return
			}
			fields[n] = string(v)
		}
	}
	if len(raw) == 0 {
		deny(w, 400, "No recording was selected.")
		return
	}
	provider, url, fileField := "OpenAI", openai+"/v1/audio/transcriptions", "file"
	if clone {
		if fields["rights"] != "yes" || fields["upload"] != "yes" || !inRange(strings.TrimSpace(fields["label"]), 50) {
			deny(w, 400, "Confirm voice rights and the upload, and enter a label.")
			return
		}
		provider, url, fileField = "ElevenLabs", eleven+"/v1/voices/add", "files"
	}
	if a.mock {
		if clone {
			out(w, 200, map[string]any{"voice_id": "demo_voice_slot_01", "requires_verification": false})
		} else {
			out(w, 200, map[string]string{"text": "ഇത് മൈക്രോഫോൺ പ്രവാഹത്തിന്റെ ഓഫ്‌ലൈൻ പരീക്ഷണമാണ്."})
		}
		return
	}
	key := fields["key"]
	if !goodKey(key) {
		deny(w, 400, "Enter the required API key locally first.")
		return
	}
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	if clone {
		_ = writer.WriteField("name", strings.TrimSpace(fields["label"]))
	} else {
		_ = writer.WriteField("model", "gpt-transcribe")
		_ = writer.WriteField("prompt", "Natural Malayalam from Kerala; retain English words where spoken.")
	}
	f, _ := writer.CreateFormFile(fileField, filename)
	_, _ = f.Write(raw)
	_ = writer.Close()
	_, res, status := a.post(r.Context(), url, writer.FormDataContentType(), provider, key, &b)
	if status != 200 {
		providerErr(w, provider, status)
		return
	}
	if clone {
		var d struct {
			Voice  string `json:"voice_id"`
			Verify bool   `json:"requires_verification"`
			Match  any    `json:"library_voice_match"`
		}
		if json.Unmarshal(res, &d) != nil || !validVoice.MatchString(d.Voice) {
			deny(w, 502, "ElevenLabs did not return a usable Voice ID.")
			return
		}
		out(w, 200, map[string]any{"voice_id": d.Voice, "requires_verification": d.Verify || d.Match != nil})
		return
	}
	var d struct{ Text string }
	if json.Unmarshal(res, &d) != nil || strings.TrimSpace(d.Text) == "" {
		deny(w, 502, "No speech was transcribed.")
		return
	}
	out(w, 200, map[string]string{"text": d.Text})
}

func (a *app) myVoices(w http.ResponseWriter, r *http.Request) {
	var o options
	if !readJSON(w, r, &o) {
		return
	}
	if a.mock {
		out(w, 200, []profile{{Label: "പ്രിയൻ · Demo", Voice: "demo_existing_voice01"}})
		return
	}
	if !goodKey(o.Eleven) {
		deny(w, 400, "Enter your ElevenLabs API key locally first.")
		return
	}
	_, b, s := a.post(r.Context(), eleven+"/v2/voices?voice_type=personal&page_size=100", "", "ElevenLabs", o.Eleven, nil)
	if s != 200 {
		providerErr(w, "ElevenLabs", s)
		return
	}
	var d struct {
		Voices []struct {
			Name   string
			ID     string `json:"voice_id"`
			Verify struct {
				Required bool `json:"requires_verification"`
				Verified bool `json:"is_verified"`
			} `json:"voice_verification"`
		}
	}
	if json.Unmarshal(b, &d) != nil {
		providerErr(w, "ElevenLabs", 502)
		return
	}
	choices := []profile{}
	for _, v := range d.Voices {
		if inRange(v.Name, 50) && validVoice.MatchString(v.ID) && (!v.Verify.Required || v.Verify.Verified) {
			choices = append(choices, profile{Label: v.Name, Voice: v.ID})
		}
	}
	out(w, 200, choices)
}
