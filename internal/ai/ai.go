// Package ai provides bounded complaint triage behind a Client interface.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/addis-eats/addis-eats-capstone/internal/complaint"
)

// TriageResult holds the classified complaint category and token usage.
type TriageResult struct {
	Category complaint.Category
	Tokens   int64
}

// Client classifies complaint text into a whitelisted Category.
type Client interface {
	ClassifyComplaint(ctx context.Context, text string) TriageResult
}

// StubClient classifies complaints deterministically offline with zero external calls.
type StubClient struct{}

func (StubClient) ClassifyComplaint(_ context.Context, text string) TriageResult {
	low := strings.ToLower(text)
	switch {
	case strings.Contains(low, "late") || strings.Contains(low, "delay") || strings.Contains(low, "slow"):
		return TriageResult{Category: complaint.CategoryLateDelivery}
	case strings.Contains(low, "wrong"):
		return TriageResult{Category: complaint.CategoryWrongItem}
	case strings.Contains(low, "missing"):
		return TriageResult{Category: complaint.CategoryMissingItem}
	case strings.Contains(low, "cold") || strings.Contains(low, "burnt") || strings.Contains(low, "spoiled") || strings.Contains(low, "quality"):
		return TriageResult{Category: complaint.CategoryFoodQuality}
	case strings.Contains(low, "charge") || strings.Contains(low, "price") || strings.Contains(low, "pay"):
		return TriageResult{Category: complaint.CategoryPaymentIssue}
	case strings.Contains(low, "courier") || strings.Contains(low, "rude") || strings.Contains(low, "driver"):
		return TriageResult{Category: complaint.CategoryCourierBehavior}
	default:
		return TriageResult{Category: complaint.CategoryOther}
	}
}

// OpenAIClient calls an OpenAI-compatible chat completions API with a daily spend cap.
type OpenAIClient struct {
	apiKey      string
	model       string
	dailyCapUSD float64
	httpClient  *http.Client

	mu       sync.Mutex
	day      string
	spentUSD float64
}

// NewOpenAIClient creates an OpenAIClient with a 4-second timeout and daily spend cap.
func NewOpenAIClient(apiKey, model string, dailyCapUSD float64) *OpenAIClient {
	return &OpenAIClient{
		apiKey:      apiKey,
		model:       model,
		dailyCapUSD: dailyCapUSD,
		httpClient:  &http.Client{Timeout: 4 * time.Second},
	}
}

func (c *OpenAIClient) ClassifyComplaint(ctx context.Context, text string) TriageResult {
	today := time.Now().UTC().Format("2006-01-02")
	c.mu.Lock()
	if c.day != today {
		c.day = today
		c.spentUSD = 0
	}
	overCap := c.spentUSD >= c.dailyCapUSD
	c.mu.Unlock()

	if overCap {
		return TriageResult{Category: complaint.CategoryUncategorised}
	}

	payload := map[string]any{
		"model": c.model,
		"messages": []map[string]string{
			{
				"role":    "system",
				"content": "Classify the food-delivery complaint into exactly one of: late_delivery, wrong_item, missing_item, food_quality, payment_issue, courier_behavior, other. Reply with only the category.",
			},
			{"role": "user", "content": text},
		},
		"max_tokens":  16,
		"temperature": 0,
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.openai.com/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return TriageResult{Category: complaint.CategoryUncategorised}
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return TriageResult{Category: complaint.CategoryUncategorised}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return TriageResult{Category: complaint.CategoryUncategorised}
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			TotalTokens int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil || len(parsed.Choices) == 0 {
		return TriageResult{Category: complaint.CategoryUncategorised}
	}

	c.mu.Lock()
	c.spentUSD += float64(parsed.Usage.TotalTokens) * 0.000001
	c.mu.Unlock()

	cat := complaint.Category(strings.TrimSpace(strings.ToLower(parsed.Choices[0].Message.Content)))
	if !complaint.ValidCategory(cat) {
		cat = complaint.CategoryUncategorised
	}
	return TriageResult{Category: cat, Tokens: parsed.Usage.TotalTokens}
}
