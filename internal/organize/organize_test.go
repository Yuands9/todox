package organize

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExtractUsesExplicitEndpointAndDraft(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/v1/chat/completions" || req.Header.Get("Authorization") != "Bearer local-test" {
			t.Error("unexpected endpoint or credential")
		}
		var request struct {
			Model    string
			Messages []message
		}
		if err := json.NewDecoder(req.Body).Decode(&request); err != nil || request.Model != "fixture" || len(request.Messages) != 2 {
			t.Errorf("invalid model request: %#v %v", request, err)
		}
		if request.Messages[1].Content == "error" {
			response.WriteHeader(http.StatusBadGateway)
			return
		}
		_, _ = response.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"测试草稿\",\"due\":\"2026-11-30\",\"steps\":[\"确认时间\"]}"}}]}`))
	}))
	defer server.Close()
	now := time.Now()
	draft, err := Extract(context.Background(), server.URL+"/v1", "fixture", "local-test", "安排测试", nil, now)
	if err != nil || draft.Title != "测试草稿" || draft.Due != "2026-11-30" || len(draft.Steps) != 1 {
		t.Fatalf("bad draft: %#v %v", draft, err)
	}
	if _, err := Extract(context.Background(), server.URL+"/v1", "fixture", "local-test", "error", nil, now); err == nil {
		t.Fatal("model error considered success")
	}
}

func TestModelDiscoveryAndMessagesProtocol(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "fixture-key" || r.Header.Get("X-Tenant") != "team" ||
			r.Header.Get("Anthropic-Version") == "" || r.Header.Get("Authorization") != "" {
			t.Error("credentials and custom headers did not match the selected protocol")
		}
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"z-model"},{"id":"a-model"},{"id":"a-model"}]}`))
		case "/v1/messages":
			var body struct {
				System   string
				Messages []message
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.System == "" || len(body.Messages) != 1 {
				t.Errorf("bad Messages request: %+v %v", body, err)
			}
			_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"{\"title\":\"检查配置\"}"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	headers, err := ParseHeaders(`{"X-Tenant":"team"}`)
	if err != nil {
		t.Fatal(err)
	}
	model := ModelConfig{Endpoint: server.URL + "/v1/messages", Model: "a-model", Protocol: Messages, Key: "fixture-key", Headers: headers, Direct: true}
	models, err := model.Models(t.Context())
	if err != nil || len(models) != 2 || models[0] != "a-model" {
		t.Fatalf("bad discovery: %v %v", models, err)
	}
	draft, err := model.Extract(t.Context(), "测试", nil, time.Now())
	if err != nil || draft.Title != "检查配置" {
		t.Fatalf("bad Messages draft: %+v %v", draft, err)
	}
	if _, err := ParseHeaders(`{"Authorization":"configured outside the credential field"}`); err == nil {
		t.Fatal("a custom header should not override authentication")
	}
}

func TestCLIReplyUsesFinalMessage(t *testing.T) {
	line := []byte(`{"type":"text","data":"unfinished"}
{"type":"result","result":"{\"title\":\"整理完成\"}"}`)
	text, err := cliReply(line)
	if err != nil {
		t.Fatal(err)
	}
	draft, err := parseDraft(text)
	if err != nil || draft.Title != "整理完成" {
		t.Fatalf("bad CLI draft: %+v %v", draft, err)
	}
}
