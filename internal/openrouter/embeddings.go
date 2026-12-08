package openrouter

import (
	"context"
	"fmt"
)

func (c *Client) Embed(ctx context.Context, model string, texts []string) ([][]float32, error) {
	vectors := make([][]float32, len(texts))
	if len(texts) == 0 {
		return vectors, nil
	}
	payload := struct {
		Model          string   `json:"model"`
		Input          []string `json:"input"`
		EncodingFormat string   `json:"encoding_format"`
	}{Model: model, Input: texts, EncodingFormat: "float"}
	var response struct {
		Model string `json:"model"`
		Data  []struct {
			Index     *int      `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}
	if err := c.post(ctx, "/api/v1/embeddings", model, payload, &response); err != nil {
		return nil, err
	}
	// OpenAI's BYOK endpoint can report its native, unqualified model ID.
	if response.Model != model && "openai/"+response.Model != model {
		return nil, fmt.Errorf("openrouter embeddings: response did not identify the requested model %s", model)
	}
	if len(response.Data) != len(texts) {
		return nil, fmt.Errorf("openrouter embeddings: got %d vectors for %d inputs", len(response.Data), len(texts))
	}
	dimensions := len(response.Data[0].Embedding)
	for _, item := range response.Data {
		if item.Index == nil || *item.Index < 0 || *item.Index >= len(texts) || vectors[*item.Index] != nil {
			return nil, fmt.Errorf("openrouter embeddings: missing, invalid, or repeated vector index")
		}
		if dimensions == 0 || len(item.Embedding) != dimensions {
			return nil, fmt.Errorf("openrouter embeddings: empty or inconsistent vector dimensions")
		}
		vectors[*item.Index] = item.Embedding
	}
	return vectors, nil
}
