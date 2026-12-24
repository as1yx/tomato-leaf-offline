package api

import (
	"net/http"
	"testing"
)

func TestAgentHeadersWithKey(t *testing.T) {
	headers := agentHeaders(AgentConfig{
		BaseURL: "https://api.moonshot.cn/v1",
		APIKey:  "secret",
		Model:   "kimi-k3",
	})
	if headers.Get("Authorization") != "Bearer secret" {
		t.Fatal("a configured key must be sent")
	}
	if headers.Get("HTTP-Referer") != "" {
		t.Fatal("other providers must not get the OpenRouter headers")
	}
}

func TestAgentHeadersWithoutKey(t *testing.T) {
	headers := agentHeaders(AgentConfig{
		BaseURL: "https://openrouter.ai/api/v1",
		Model:   "openrouter/auto",
	})
	if headers.Get("Authorization") != "" {
		t.Fatal("an empty key must send no authorization header")
	}
	if headers.Get("HTTP-Referer") == "" || headers.Get("X-Title") == "" {
		t.Fatal("OpenRouter needs its attribution headers")
	}
	if headers.Get("Content-Type") != "application/json" {
		t.Fatal("the content type is always required")
	}
}

func TestAgentHeadersKeepTheContentType(t *testing.T) {
	headers := agentHeaders(AgentConfig{BaseURL: "https://example.com/v1", Model: "m"})
	if headers.Get("Content-Type") != "application/json" {
		t.Fatal("the content type is always required")
	}
	var _ http.Header = headers
}
