package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseClassifyResponse(t *testing.T) {
	cases := []struct {
		raw      string
		wantCat  string
		wantConf float64
		wantErr  bool
	}{
		{`{"category":"PDF Documents","confidence":0.91,"reason":"financial report"}`, "PDF Documents", 0.91, false},
		{"```json\n{\"category\":\"Images\",\"confidence\":0.8}\n```", "Images", 0.8, false},
		{`Sure! {"category":"Audio","confidence":0.75} hope this helps`, "Audio", 0.75, false},
		{`not json at all`, "", 0, true},
	}
	for _, tc := range cases {
		res, err := parseClassifyResponse(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("raw=%q err=%v wantErr=%v", tc.raw, err, tc.wantErr)
			continue
		}
		if err == nil && (res.Category != tc.wantCat || res.Confidence != tc.wantConf) {
			t.Errorf("raw=%q got=(%q,%v) want=(%q,%v)", tc.raw, res.Category, res.Confidence, tc.wantCat, tc.wantConf)
		}
	}
}

func TestAIClassifierCacheAndRedaction(t *testing.T) {
	var chatCalls atomic.Int32
	var seenPrompt atomic.Value

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"models": []map[string]string{{"name": "llama3.2:latest"}},
			})
		case "/api/chat":
			chatCalls.Add(1)
			var req chatRequest
			_ = json.NewDecoder(r.Body).Decode(&req)
			if len(req.Messages) >= 2 {
				seenPrompt.Store(req.Messages[1].Content)
			}
			_ = json.NewEncoder(w).Encode(chatResponse{
				Message: chatMessage{
					Role:    "assistant",
					Content: `{"category":"Data & Config","confidence":0.88,"reason":"config content"}`,
				},
			})
		}
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "llama3.2", 5*time.Second)
	st := client.Probe(context.Background())
	if !st.Available || !st.ModelFound {
		t.Fatalf("expected Ollama ready, got %+v", st)
	}

	dir := t.TempDir()
	cachePath := filepath.Join(dir, "cache.json")
	cache, err := NewCacheAt(cachePath)
	if err != nil {
		t.Fatal(err)
	}

	// File containing a secret line should be redacted.
	secretFile := filepath.Join(dir, "weird_blob")
	if err := os.WriteFile(secretFile, []byte("host=localhost\napi_key=SUPER_SECRET_12345\nport=8080\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cls := NewAIClassifier(client, []string{"Data & Config", "Documents & Text"},
		WithCache(cache),
		WithRedactSensitive(true),
	)

	res, err := cls.Classify(context.Background(), ClassifyRequest{Path: secretFile, Name: "weird_blob", Size: 42})
	if err != nil {
		t.Fatalf("Classify failed: %v", err)
	}
	if res.Category != "Data & Config" || res.Cached {
		t.Fatalf("unexpected first result: %+v", res)
	}
	if prompt, _ := seenPrompt.Load().(string); prompt == "" || contains(prompt, "SUPER_SECRET_12345") {
		t.Errorf("secret was not redacted from prompt: %q", prompt)
	}
	if err := cls.SaveCache(); err != nil {
		t.Fatal(err)
	}

	// Second classifier loading persisted cache should hit cache without calling Ollama.
	cache2, err := NewCacheAt(cachePath)
	if err != nil {
		t.Fatal(err)
	}
	cls2 := NewAIClassifier(client, []string{"Data & Config", "Documents & Text"}, WithCache(cache2))
	res2, err := cls2.Classify(context.Background(), ClassifyRequest{Path: secretFile, Name: "weird_blob", Size: 42})
	if err != nil {
		t.Fatalf("cached Classify failed: %v", err)
	}
	if !res2.Cached || chatCalls.Load() != 1 {
		t.Errorf("expected persistent cache hit with 1 total HTTP call, got cached=%v calls=%d", res2.Cached, chatCalls.Load())
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || indexStr(s, sub) >= 0)
}

func indexStr(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
