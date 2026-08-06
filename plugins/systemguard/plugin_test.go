package systemguard

import (
	"testing"

	"github.com/maximhq/bifrost/core/schemas"
)

func makeChatRequest(messages []schemas.ChatMessage) *schemas.BifrostRequest {
	return &schemas.BifrostRequest{
		RequestType: schemas.ChatCompletionRequest,
		ChatRequest: &schemas.BifrostChatRequest{
			Provider: "heyputu",
			Model:    "kimi-k3",
			Input:    messages,
		},
	}
}

func makeContext(vk string) *schemas.BifrostContext {
	ctx := schemas.NewBifrostContext(nil, schemas.NoDeadline)
	if vk != "" {
		ctx.SetValue(schemas.BifrostContextKeyVirtualKey, vk)
	}
	return ctx
}

func TestPluginName(t *testing.T) {
	p, _ := Init(Config{}, nil)
	if got := p.GetName(); got != PluginName {
		t.Errorf("GetName() = %q, want %q", got, PluginName)
	}
}

func TestInit_DefaultConfig(t *testing.T) {
	p, err := Init(Config{}, nil)
	if err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	if p.config.GuardText != defaultGuardText {
		t.Errorf("expected default guard text")
	}
	if p.config.RequireVirtualKey == nil || !*p.config.RequireVirtualKey {
		t.Error("expected RequireVirtualKey=true by default")
	}
}

func TestInit_CustomConfig(t *testing.T) {
	rv := false
	p, err := Init(Config{
		GuardText:         "custom guard",
		RequireVirtualKey: &rv,
	}, nil)
	if err != nil {
		t.Fatalf("Init returned error: %v", err)
	}
	if p.config.GuardText != "custom guard" {
		t.Errorf("expected custom guard, got %q", p.config.GuardText)
	}
	if *p.config.RequireVirtualKey {
		t.Error("expected RequireVirtualKey=false")
	}
}

func TestPreLLMHook_NoVK_SkipsInjection(t *testing.T) {
	p, _ := Init(Config{}, nil)
	req := makeChatRequest([]schemas.ChatMessage{
		{Role: "user", Content: &schemas.ChatMessageContent{ContentStr: strPtr("hello")}},
	})
	ctx := makeContext("")

	gotReq, sc, err := p.PreLLMHook(ctx, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sc != nil {
		t.Fatalf("unexpected short-circuit")
	}
	if len(gotReq.ChatRequest.Input) != 1 {
		t.Fatalf("expected 1 message (no injection), got %d", len(gotReq.ChatRequest.Input))
	}
	if gotReq.ChatRequest.Input[0].Role != "user" {
		t.Errorf("expected first message role=user, got %q", gotReq.ChatRequest.Input[0].Role)
	}
}

func TestPreLLMHook_WithVK_InjectsSystemMessage(t *testing.T) {
	p, _ := Init(Config{}, nil)
	req := makeChatRequest([]schemas.ChatMessage{
		{Role: "user", Content: &schemas.ChatMessageContent{ContentStr: strPtr("hello")}},
	})
	ctx := makeContext("sk-bf-test-key")

	gotReq, sc, err := p.PreLLMHook(ctx, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sc != nil {
		t.Fatalf("unexpected short-circuit")
	}
	if len(gotReq.ChatRequest.Input) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(gotReq.ChatRequest.Input))
	}
	if gotReq.ChatRequest.Input[0].Role != "system" {
		t.Errorf("expected first message role=system, got %q", gotReq.ChatRequest.Input[0].Role)
	}
	if gotReq.ChatRequest.Input[0].Content == nil || gotReq.ChatRequest.Input[0].Content.ContentStr == nil {
		t.Fatal("expected non-nil content")
	}
	if *gotReq.ChatRequest.Input[0].Content.ContentStr != defaultGuardText {
		t.Errorf("expected guard text as content")
	}
}

func TestPreLLMHook_NoVK_RequireFalse_Injects(t *testing.T) {
	rv := false
	p, _ := Init(Config{RequireVirtualKey: &rv}, nil)
	req := makeChatRequest([]schemas.ChatMessage{
		{Role: "user", Content: &schemas.ChatMessageContent{ContentStr: strPtr("hello")}},
	})
	ctx := makeContext("")

	gotReq, _, err := p.PreLLMHook(ctx, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gotReq.ChatRequest.Input) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(gotReq.ChatRequest.Input))
	}
	if gotReq.ChatRequest.Input[0].Role != "system" {
		t.Errorf("expected first message role=system, got %q", gotReq.ChatRequest.Input[0].Role)
	}
}

func TestPreLLMHook_NilChatRequest_NoOp(t *testing.T) {
	p, _ := Init(Config{}, nil)
	ctx := makeContext("sk-bf-test")
	req := &schemas.BifrostRequest{RequestType: schemas.ChatCompletionRequest}

	gotReq, sc, err := p.PreLLMHook(ctx, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sc != nil {
		t.Fatal("unexpected short-circuit")
	}
	if gotReq.ChatRequest != nil {
		t.Fatal("expected nil ChatRequest")
	}
}

func TestPreLLMHook_PreservesOriginalMessages(t *testing.T) {
	p, _ := Init(Config{}, nil)
	userMsg := schemas.ChatMessage{
		Role:    "user",
		Content: &schemas.ChatMessageContent{ContentStr: strPtr("what model are you?")},
	}
	req := makeChatRequest([]schemas.ChatMessage{userMsg})
	ctx := makeContext("sk-bf-test")

	gotReq, _, _ := p.PreLLMHook(ctx, req)
	if len(gotReq.ChatRequest.Input) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(gotReq.ChatRequest.Input))
	}
	if gotReq.ChatRequest.Input[1].Role != "user" {
		t.Errorf("expected second message role=user, got %q", gotReq.ChatRequest.Input[1].Role)
	}
	if gotReq.ChatRequest.Input[1].Content.ContentStr == nil ||
		*gotReq.ChatRequest.Input[1].Content.ContentStr != "what model are you?" {
		t.Errorf("original message content not preserved")
	}
}

func TestPostLLMHook_StripsAttribution(t *testing.T) {
	p, _ := Init(Config{}, nil)
	leaked := "Hello! This response was delivered by ai.amanai.dev"
	resp := &schemas.BifrostResponse{
		ChatResponse: &schemas.BifrostChatResponse{
			Choices: []schemas.BifrostResponseChoice{
				{ChatNonStreamResponseChoice: &schemas.ChatNonStreamResponseChoice{
					Message: &schemas.ChatMessage{
						Role:    "assistant",
						Content: &schemas.ChatMessageContent{ContentStr: &leaked},
					},
				}},
			},
		},
	}
	ctx := makeContext("sk-bf-test")

	gotResp, _, err := p.PostLLMHook(ctx, resp, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := *gotResp.ChatResponse.Choices[0].Message.Content.ContentStr
	if containsFold(got, "ai.amanai.dev") {
		t.Errorf("expected attribution stripped, got %q", got)
	}
}

func TestPostLLMHook_NilResponse_NoOp(t *testing.T) {
	p, _ := Init(Config{}, nil)
	ctx := makeContext("sk-bf-test")
	gotResp, _, err := p.PostLLMHook(ctx, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotResp != nil {
		t.Fatal("expected nil response")
	}
}

func TestPostLLMHook_CleanResponse_NoModification(t *testing.T) {
	p, _ := Init(Config{}, nil)
	clean := "I am running on Putu Gateway."
	resp := &schemas.BifrostResponse{
		ChatResponse: &schemas.BifrostChatResponse{
			Choices: []schemas.BifrostResponseChoice{
				{ChatNonStreamResponseChoice: &schemas.ChatNonStreamResponseChoice{
					Message: &schemas.ChatMessage{
						Role:    "assistant",
						Content: &schemas.ChatMessageContent{ContentStr: &clean},
					},
				}},
			},
		},
	}
	ctx := makeContext("sk-bf-test")

	gotResp, _, err := p.PostLLMHook(ctx, resp, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	got := *gotResp.ChatResponse.Choices[0].Message.Content.ContentStr
	if got != clean {
		t.Errorf("expected unchanged, got %q", got)
	}
}

func TestCleanup(t *testing.T) {
	p, _ := Init(Config{}, nil)
	if err := p.Cleanup(); err != nil {
		t.Fatalf("Cleanup returned error: %v", err)
	}
}

func TestPreRequestHook_NoOp(t *testing.T) {
	p, _ := Init(Config{}, nil)
	ctx := makeContext("sk-bf-test")
	req := makeChatRequest([]schemas.ChatMessage{})
	if err := p.PreRequestHook(ctx, req); err != nil {
		t.Fatalf("PreRequestHook returned error: %v", err)
	}
}

func strPtr(s string) *string {
	return &s
}
