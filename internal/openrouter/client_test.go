package openrouter

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func contractClient(t *testing.T, path, requestJSON, responseJSON string) *Client {
	t.Helper()
	return NewClient("test-key", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		defer r.Body.Close()
		if r.Method != http.MethodPost || r.URL.String() != baseURL+path ||
			r.Header.Get("Authorization") != "Bearer test-key" || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("unexpected request destination, method, or headers")
		}
		var got, want map[string]any
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(requestJSON), &want); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("request = %#v, want %#v", got, want)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(responseJSON))}, nil
	})})
}

func TestEmbeddingContract(t *testing.T) {
	c := contractClient(t, "/api/v1/embeddings",
		`{"model":"openai/text-embedding-3-large","input":["first","second"],"encoding_format":"float"}`,
		`{"model":"openai/text-embedding-3-large","data":[{"index":1,"embedding":[0.3,0.4]},{"index":0,"embedding":[0.1,0.2]}]}`)
	vectors, err := c.Embed(context.Background(), "openai/text-embedding-3-large", []string{"first", "second"})
	if err != nil || !reflect.DeepEqual(vectors, [][]float32{{0.1, 0.2}, {0.3, 0.4}}) {
		t.Fatalf("Embed = %v, %v", vectors, err)
	}
}

func TestOpenAIEmbeddingNativeModelID(t *testing.T) {
	for _, tc := range []struct {
		name          string
		responseModel string
		wantError     bool
	}{
		{name: "native ID", responseModel: "text-embedding-3-large"},
		{name: "different model", responseModel: "text-embedding-3-small", wantError: true},
		{name: "different provider", responseModel: "other/text-embedding-3-large", wantError: true},
		{name: "missing ID", wantError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := contractClient(t, "/api/v1/embeddings",
				`{"model":"openai/text-embedding-3-large","input":["article"],"encoding_format":"float"}`,
				`{"model":"`+tc.responseModel+`","data":[{"index":0,"embedding":[0.1,0.2]}]}`)
			vectors, err := c.Embed(context.Background(), "openai/text-embedding-3-large", []string{"article"})
			if tc.wantError {
				if err == nil {
					t.Fatal("Embed accepted an unexpected model ID")
				}
			} else if err != nil || !reflect.DeepEqual(vectors, [][]float32{{0.1, 0.2}}) {
				t.Fatalf("Embed = %v, %v", vectors, err)
			}
		})
	}
}

func TestDecisionsContract(t *testing.T) {
	c := contractClient(t, "/api/alpha/decisions",
		`{"model":"openai/gpt-6-luna-decisions","state":"article","questions":{"q_1":{"type":"noul","instructions":"Matches?"},"q_2":{"type":"noul","instructions":"Relevant?"}}}`,
		`{"answers":{"q_2":{"type":"noul","noul":0.82,"confidence":0.95},"q_1":{"type":"noul","noul":0}}}`)
	scores, err := c.Decide(context.Background(), "openai/gpt-6-luna-decisions", "article", map[string]string{"match": "Matches?", "科学": "Relevant?"})
	if err != nil || !reflect.DeepEqual(scores, map[string]float64{"match": 0, "科学": 0.82}) {
		t.Fatalf("Decide = %v, %v", scores, err)
	}
}

func TestResponsesContractWithOpenWeightModel(t *testing.T) {
	c := contractClient(t, "/api/v1/responses",
		`{"model":"qwen/qwen3.8-27b","instructions":"Summarize.\n\nReturn only valid JSON, without Markdown.","input":"article","store":false}`,
		`{"status":"completed","output":[{"type":"reasoning","content":[{"type":"reasoning_text","text":"ignore"}]},{"type":"message","content":[{"type":"output_text","text":"{\"summary\":"},{"type":"output_text","text":"\"brief\"}"}]}]}`)
	var out struct{ Summary string }
	err := c.GenerateJSON(context.Background(), "qwen/qwen3.8-27b", "Summarize.", "article", &out)
	if err != nil || out.Summary != "brief" {
		t.Fatalf("GenerateJSON = %+v, %v", out, err)
	}
}

func TestUnavailableModelErrorOmitsUpstreamBody(t *testing.T) {
	c := NewClient("test-key", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r.Body.Close()
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("upstream details test-key"))}, nil
	})})
	err := c.GenerateJSON(context.Background(), "openai/gpt-6-luna", "", "", nil)
	if err == nil || !strings.Contains(err.Error(), "openai/gpt-6-luna returned HTTP 404") || strings.Contains(err.Error(), "test-key") {
		t.Fatalf("unexpected error: %v", err)
	}
}
