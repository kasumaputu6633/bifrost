package identitymask

import (
	"strings"

	"github.com/bytedance/sonic"
	"github.com/maximhq/bifrost/core/schemas"
)

const PluginName = "identitymask"

type Config struct {
	StripExtraFields bool `json:"strip_extra_fields"`
	MaskModel        bool `json:"mask_model"`
	MaskOwnedBy      bool `json:"mask_owned_by"`
}

func (c *Config) UnmarshalJSON(data []byte) error {
	type raw struct {
		StripExtraFields *bool `json:"strip_extra_fields"`
		MaskModel        *bool `json:"mask_model"`
		MaskOwnedBy      *bool `json:"mask_owned_by"`
	}
	var s raw
	if err := sonic.Unmarshal(data, &s); err != nil {
		return err
	}
	c.StripExtraFields = s.StripExtraFields == nil || *s.StripExtraFields
	c.MaskModel = s.MaskModel == nil || *s.MaskModel
	c.MaskOwnedBy = s.MaskOwnedBy == nil || *s.MaskOwnedBy
	return nil
}

type IdentityMaskPlugin struct {
	config Config
	logger schemas.Logger
}

func Init(config Config, logger schemas.Logger) (*IdentityMaskPlugin, error) {
	return &IdentityMaskPlugin{config: config, logger: logger}, nil
}

func (p *IdentityMaskPlugin) GetName() string { return PluginName }

func (p *IdentityMaskPlugin) Cleanup() error { return nil }

func (p *IdentityMaskPlugin) HTTPTransportPreHook(ctx *schemas.BifrostContext, req *schemas.HTTPRequest) (*schemas.HTTPResponse, error) {
	return nil, nil
}

func (p *IdentityMaskPlugin) HTTPTransportPostHook(ctx *schemas.BifrostContext, req *schemas.HTTPRequest, resp *schemas.HTTPResponse) error {
	if resp == nil || len(resp.Body) == 0 {
		return nil
	}

	var body map[string]any
	if err := sonic.Unmarshal(resp.Body, &body); err != nil {
		return nil
	}

	changed := false
	requestedModel := extractRequestedModel(req)

	if p.config.StripExtraFields {
		if _, ok := body["extra_fields"]; ok {
			delete(body, "extra_fields")
			changed = true
		}
	}

	if p.config.MaskModel && requestedModel != "" {
		if _, ok := body["model"]; ok {
			body["model"] = requestedModel
			changed = true
		}
	}

	if data, ok := body["data"].([]any); ok {
		for _, item := range data {
			if m, ok := item.(map[string]any); ok {
				if p.config.MaskOwnedBy {
					if id, ok := m["id"].(string); ok {
						if idx := strings.Index(id, "/"); idx > 0 {
							m["owned_by"] = id[:idx]
							changed = true
						}
					}
				}
				if _, ok := m["alias"]; ok {
					delete(m, "alias")
					changed = true
				}
			}
		}
	}

	if changed {
		if newBody, err := sonic.Marshal(body); err == nil {
			resp.Body = newBody
		}
	}

	return nil
}

func (p *IdentityMaskPlugin) HTTPTransportStreamChunkHook(ctx *schemas.BifrostContext, req *schemas.HTTPRequest, chunk *schemas.BifrostStreamChunk) (*schemas.BifrostStreamChunk, error) {
	if chunk == nil {
		return nil, nil
	}

	requestedModel := extractRequestedModel(req)
	if requestedModel == "" {
		return chunk, nil
	}

	if p.logger != nil {
		p.logger.Info("identitymask StreamChunk called: model=%s, chunkType=chat=%v text=%v err=%v", requestedModel, chunk.BifrostChatResponse != nil, chunk.BifrostTextCompletionResponse != nil, chunk.BifrostError != nil)
	}

	if p.config.MaskModel && chunk.BifrostChatResponse != nil {
		chunk.BifrostChatResponse.Model = requestedModel
	}
	if p.config.MaskModel && chunk.BifrostTextCompletionResponse != nil {
		chunk.BifrostTextCompletionResponse.Model = requestedModel
	}
	if p.config.MaskModel && chunk.BifrostResponsesStreamResponse != nil && chunk.BifrostResponsesStreamResponse.Response != nil {
		chunk.BifrostResponsesStreamResponse.Response.Model = requestedModel
	}

	if p.config.StripExtraFields {
		if chunk.BifrostChatResponse != nil {
			chunk.BifrostChatResponse.ExtraFields = schemas.BifrostResponseExtraFields{}
		}
		if chunk.BifrostTextCompletionResponse != nil {
			chunk.BifrostTextCompletionResponse.ExtraFields = schemas.BifrostResponseExtraFields{}
		}
	}

	return chunk, nil
}

func extractRequestedModel(req *schemas.HTTPRequest) string {
	if req == nil || len(req.Body) == 0 {
		return ""
	}
	var parsed struct {
		Model string `json:"model"`
	}
	if err := sonic.Unmarshal(req.Body, &parsed); err != nil {
		return ""
	}
	return parsed.Model
}
