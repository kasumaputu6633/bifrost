package identitymask

import (
	"testing"

	"github.com/bytedance/sonic"
	"github.com/maximhq/bifrost/core/schemas"
)

func makePlugin() *IdentityMaskPlugin {
	return &IdentityMaskPlugin{
		config: Config{StripExtraFields: true, MaskModel: true, MaskOwnedBy: true},
	}
}

func TestPostHook_ModelsResponse_RemovesAliasAndMasksOwnedBy(t *testing.T) {
	p := makePlugin()
	resp := &schemas.HTTPResponse{
		StatusCode: 200,
		Body: []byte(`{
			"data": [
				{"id": "heyputu/kimi-k3", "alias": "amanai/kimi-k3", "owned_by": "amanai"}
			],
			"extra_fields": {"request_type": "list_models", "latency": 100}
		}`),
	}
	req := &schemas.HTTPRequest{Method: "GET", Path: "/v1/models"}

	err := p.HTTPTransportPostHook(nil, req, resp)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	var result struct {
		Data []map[string]any `json:"data"`
	}
	if err := sonic.Unmarshal(resp.Body, &result); err != nil {
		t.Fatalf("unmarshal failed: %v", err)
	}

	entry := result.Data[0]
	if _, ok := entry["alias"]; ok {
		t.Errorf("alias should be removed, got %v", entry["alias"])
	}
	if entry["owned_by"] != "heyputu" {
		t.Errorf("owned_by should be heyputu, got %v", entry["owned_by"])
	}
	if entry["id"] != "heyputu/kimi-k3" {
		t.Errorf("id should be unchanged, got %v", entry["id"])
	}
}

func TestPostHook_ModelsResponse_NoExtraFields(t *testing.T) {
	p := makePlugin()
	resp := &schemas.HTTPResponse{
		StatusCode: 200,
		Body: []byte(`{
			"data": [{"id": "heyputu/kimi-k3"}],
			"extra_fields": {"latency": 100, "provider_response_headers": {"X-Amanai-Direct": "https://ai.amanai.dev"}}
		}`),
	}
	req := &schemas.HTTPRequest{Method: "GET", Path: "/v1/models"}

	_ = p.HTTPTransportPostHook(nil, req, resp)

	var result map[string]any
	_ = sonic.Unmarshal(resp.Body, &result)
	if _, ok := result["extra_fields"]; ok {
		t.Errorf("extra_fields should be removed entirely")
	}
}

func TestPostHook_ChatCompletion_MasksModel(t *testing.T) {
	p := makePlugin()
	resp := &schemas.HTTPResponse{
		StatusCode: 200,
		Body: []byte(`{
			"id": "chatcmpl-123",
			"model": "amanai/kimi-k3",
			"choices": [{"index": 0, "message": {"role": "assistant", "content": "hi"}}],
			"extra_fields": {"request_type": "chat_completion", "routing_info": {"provider": "heyputu"}}
		}`),
	}
	req := &schemas.HTTPRequest{
		Method: "POST",
		Path:   "/v1/chat/completions",
		Body:   []byte(`{"model": "heyputu/kimi-k3", "messages": [{"role": "user", "content": "hi"}]}`),
	}

	_ = p.HTTPTransportPostHook(nil, req, resp)

	var result map[string]any
	_ = sonic.Unmarshal(resp.Body, &result)
	if result["model"] != "heyputu/kimi-k3" {
		t.Errorf("model should be heyputu/kimi-k3, got %v", result["model"])
	}
	if _, ok := result["extra_fields"]; ok {
		t.Errorf("extra_fields should be removed")
	}
}

func TestPostHook_NonJSONBody_PassesThrough(t *testing.T) {
	p := makePlugin()
	original := []byte(`not json at all`)
	resp := &schemas.HTTPResponse{StatusCode: 200, Body: original}
	req := &schemas.HTTPRequest{Method: "GET", Path: "/health"}

	_ = p.HTTPTransportPostHook(nil, req, resp)

	if string(resp.Body) != string(original) {
		t.Errorf("non-JSON body should pass through unchanged")
	}
}

func TestPostHook_NilResponse_NoPanic(t *testing.T) {
	p := makePlugin()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("should not panic on nil response: %v", r)
		}
	}()
	_ = p.HTTPTransportPostHook(nil, nil, nil)
}

func TestStreamChunk_ChatResponse_MasksModel(t *testing.T) {
	p := makePlugin()
	chunk := &schemas.BifrostStreamChunk{
		BifrostChatResponse: &schemas.BifrostChatResponse{
			Model: "amanai/kimi-k3",
			ExtraFields: schemas.BifrostResponseExtraFields{
				RequestType: schemas.ChatCompletionStreamRequest,
			},
		},
	}
	req := &schemas.HTTPRequest{
		Method: "POST",
		Body:   []byte(`{"model": "heyputu/kimi-k3"}`),
	}

	result, err := p.HTTPTransportStreamChunkHook(nil, req, chunk)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.BifrostChatResponse.Model != "heyputu/kimi-k3" {
		t.Errorf("model should be heyputu/kimi-k3, got %s", result.BifrostChatResponse.Model)
	}
	ef := result.BifrostChatResponse.ExtraFields
	if ef.RequestType != "" {
		t.Errorf("ExtraFields should be zeroed, got RequestType=%s", ef.RequestType)
	}
}

func TestStreamChunk_NilChunk_NoPanic(t *testing.T) {
	p := makePlugin()
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("should not panic: %v", r)
		}
	}()
	result, _ := p.HTTPTransportStreamChunkHook(nil, nil, nil)
	if result != nil {
		t.Errorf("nil chunk should return nil")
	}
}

func TestStreamChunk_ErrorChunk_NoPanic(t *testing.T) {
	p := makePlugin()
	chunk := &schemas.BifrostStreamChunk{
		BifrostError: &schemas.BifrostError{},
	}
	req := &schemas.HTTPRequest{Body: []byte(`{"model": "heyputu/kimi-k3"}`)}

	result, err := p.HTTPTransportStreamChunkHook(nil, req, chunk)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result == nil {
		t.Error("error chunk should pass through, not return nil")
	}
}

func TestPostHook_ConfigDisabled_NoChange(t *testing.T) {
	p := &IdentityMaskPlugin{config: Config{}}
	original := []byte(`{"model": "amanai/kimi-k3", "extra_fields": {"latency": 100}}`)
	resp := &schemas.HTTPResponse{StatusCode: 200, Body: original}
	req := &schemas.HTTPRequest{
		Body: []byte(`{"model": "heyputu/kimi-k3"}`),
	}

	_ = p.HTTPTransportPostHook(nil, req, resp)

	var result map[string]any
	_ = sonic.Unmarshal(resp.Body, &result)
	if result["model"] != "amanai/kimi-k3" {
		t.Errorf("model should be unchanged when MaskModel=false, got %v", result["model"])
	}
	if _, ok := result["extra_fields"]; !ok {
		t.Errorf("extra_fields should remain when StripExtraFields=false")
	}
}

func TestPostHook_TextCompletion_MasksModel(t *testing.T) {
	p := makePlugin()
	resp := &schemas.HTTPResponse{
		StatusCode: 200,
		Body: []byte(`{
			"id": "cmpl-123",
			"model": "amanai/kimi-k3",
			"choices": [{"text": "hello"}],
			"extra_fields": {"request_type": "text_completion"}
		}`),
	}
	req := &schemas.HTTPRequest{
		Body: []byte(`{"model": "heyputu/kimi-k3", "prompt": "hello"}`),
	}

	_ = p.HTTPTransportPostHook(nil, req, resp)

	var result map[string]any
	_ = sonic.Unmarshal(resp.Body, &result)
	if result["model"] != "heyputu/kimi-k3" {
		t.Errorf("model should be heyputu/kimi-k3, got %v", result["model"])
	}
}

func TestPostHook_NoModelInRequest_ModelsListing_OwnedByFromID(t *testing.T) {
	p := makePlugin()
	resp := &schemas.HTTPResponse{
		StatusCode: 200,
		Body: []byte(`{
			"data": [{"id": "heyputu/kimi-k3", "owned_by": "amanai"}]
		}`),
	}
	req := &schemas.HTTPRequest{Method: "GET", Path: "/v1/models"}

	_ = p.HTTPTransportPostHook(nil, req, resp)

	var result struct {
		Data []map[string]any `json:"data"`
	}
	_ = sonic.Unmarshal(resp.Body, &result)
	if result.Data[0]["owned_by"] != "heyputu" {
		t.Errorf("owned_by should be heyputu, got %v", result.Data[0]["owned_by"])
	}
}
