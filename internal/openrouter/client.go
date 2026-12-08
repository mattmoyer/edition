// Package openrouter implements Edition's AI interfaces for OpenRouter.
package openrouter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const (
	baseURL          = "https://openrouter.ai"
	maxResponseBytes = 32 << 20
)

var modelSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*$`)

type Client struct {
	apiKey string
	http   *http.Client
}

func NewClient(apiKey string, httpClient *http.Client) *Client {
	client := http.Client{Timeout: 5 * time.Minute}
	if httpClient != nil {
		client = *httpClient
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &Client{apiKey: apiKey, http: &client}
}

func (c *Client) post(ctx context.Context, path, model string, payload, out any) error {
	if !modelSlug.MatchString(model) || strings.HasPrefix(model, "openrouter/") {
		return fmt.Errorf("openrouter %s: expected a concrete model slug", path)
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("openrouter %s: encode request", path)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("openrouter %s: build request", path)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("openrouter %s: %w", path, ctx.Err())
		}
		return fmt.Errorf("openrouter %s: request failed", path)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return fmt.Errorf("openrouter %s: %s returned HTTP %d (check model access and workspace routing)", path, model, res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil || len(data) > maxResponseBytes {
		return fmt.Errorf("openrouter %s: could not read response within size limit", path)
	}

	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("openrouter %s: unexpected response format", path)
	}
	return nil
}
