package openrouter

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
)

func (c *Client) Decide(ctx context.Context, model, state string, prompts map[string]string) (map[string]float64, error) {
	type question struct {
		Type         string `json:"type"`
		Instructions string `json:"instructions"`
	}
	payload := struct {
		Model     string              `json:"model"`
		State     string              `json:"state"`
		Questions map[string]question `json:"questions"`
	}{Model: model, State: state, Questions: make(map[string]question, len(prompts))}
	// Use portable wire keys even when Edition passes Unicode topic slugs.
	keys := make(map[string]string, len(prompts))
	for index, key := range slices.Sorted(maps.Keys(prompts)) {
		wireKey := "q_" + strconv.Itoa(index+1)
		keys[wireKey] = key
		payload.Questions[wireKey] = question{Type: "noul", Instructions: prompts[key]}
	}

	probabilities := make(map[string]float64, len(prompts))
	if len(prompts) == 0 {
		return probabilities, nil
	}
	var response struct {
		Answers map[string]struct {
			Type string   `json:"type"`
			Noul *float64 `json:"noul"`
		} `json:"answers"`
	}
	if err := c.post(ctx, "/api/alpha/decisions", model, payload, &response); err != nil {
		return nil, err
	}
	for wireKey, key := range keys {
		answer := response.Answers[wireKey]
		if answer.Type != "noul" || answer.Noul == nil || *answer.Noul < 0 || *answer.Noul > 1 {
			return nil, fmt.Errorf("openrouter decisions: missing or invalid noul answer for %q", key)
		}
		probabilities[key] = *answer.Noul
	}
	return probabilities, nil
}
