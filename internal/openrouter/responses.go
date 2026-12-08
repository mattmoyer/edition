package openrouter

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

func (c *Client) GenerateJSON(ctx context.Context, model, instructions, input string, out any) error {
	payload := struct {
		Model        string `json:"model"`
		Instructions string `json:"instructions"`
		Input        string `json:"input"`
		Store        bool   `json:"store"`
	}{
		Model:        model,
		Instructions: instructions + "\n\nReturn only valid JSON, without Markdown.",
		Input:        input,
		Store:        false,
	}
	var response struct {
		Error  json.RawMessage `json:"error"`
		Status string          `json:"status"`
		Output []struct {
			Type    string `json:"type"`
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
		} `json:"output"`
	}
	if err := c.post(ctx, "/api/v1/responses", model, payload, &response); err != nil {
		return err
	}
	if response.Status != "completed" || (len(response.Error) != 0 && string(response.Error) != "null") {
		return fmt.Errorf("openrouter responses: generation did not complete")
	}
	var output strings.Builder
	for _, item := range response.Output {
		if item.Type != "message" {
			continue
		}
		for _, part := range item.Content {
			if part.Type == "refusal" {
				return fmt.Errorf("openrouter responses: model refused the request")
			}
			if part.Type == "output_text" {
				output.WriteString(part.Text)
			}
		}
	}
	value := strings.TrimSpace(output.String())
	if strings.HasPrefix(value, "```") && strings.HasSuffix(value, "```") {
		if fence, body, ok := strings.Cut(value, "\n"); ok && (fence == "```json" || fence == "```") {
			value = strings.TrimSuffix(body, "```")
		}
	}
	if out == nil {
		if !json.Valid([]byte(value)) {
			return fmt.Errorf("openrouter responses: model output is not valid JSON")
		}
	} else if err := json.Unmarshal([]byte(value), out); err != nil {
		return fmt.Errorf("openrouter responses: model output does not match the expected JSON")
	}
	return nil
}
