package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

type Envelope struct {
	OK       bool            `json:"ok"`
	Data     json.RawMessage `json:"data"`
	Error    json.RawMessage `json:"error"`
	Metadata json.RawMessage `json:"metadata"`
}

type Client struct {
	BaseURL string
	Key     string
	HTTP    *http.Client
}

func NewClient() (*Client, error) {
	key := os.Getenv("INFRAI_API_KEY")
	if key == "" {
		return nil, errors.New("INFRAI_API_KEY is required")
	}
	return &Client{BaseURL: "https://api.infrai.cc/v1", Key: key, HTTP: &http.Client{Timeout: 20 * time.Second}}, nil
}

func (c *Client) Do(method, path string, body any, out any) error {
	var payload []byte
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = encoded
	}
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequest(method, c.BaseURL+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.Key)
		req.Header.Set("Content-Type", "application/json")
		res, err := c.HTTP.Do(req)
		if err != nil {
			return err
		}
		raw, readErr := io.ReadAll(res.Body)
		res.Body.Close()
		if readErr != nil {
			return readErr
		}
		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			return fmt.Errorf("decode envelope: %w", err)
		}
		if res.StatusCode == http.StatusTooManyRequests && attempt < 2 {
			delay := time.Duration(1<<attempt) * time.Second
			if value := res.Header.Get("Retry-After"); value != "" {
				if seconds, parseErr := time.ParseDuration(value + "s"); parseErr == nil {
					delay = seconds
				}
			}
			time.Sleep(delay)
			continue
		}
		if !env.OK {
			return fmt.Errorf("infrai request rejected (http %d): %s", res.StatusCode, string(env.Error))
		}
		if res.StatusCode >= 500 {
			return fmt.Errorf("server response: http %d", res.StatusCode)
		}
		if out != nil && len(env.Data) > 0 {
			return json.Unmarshal(env.Data, out)
		}
		return nil
	}
	return errors.New("request retry limit reached")
}

type Key struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}
type Budget struct {
	HardCapUSD float64 `json:"hard_cap_usd"`
	Period     string  `json:"period"`
}
type KeyAudit struct {
	Keys   []Key
	Budget Budget
}

type keyListResponse struct {
	Items      []Key  `json:"items"`
	NextCursor string `json:"next_cursor"`
	Count      int    `json:"count"`
}

func (c *Client) Audit() (KeyAudit, error) {
	var keyList keyListResponse
	if err := c.Do(http.MethodGet, "/account/keys/list", nil, &keyList); err != nil {
		return KeyAudit{}, err
	}
	var budget Budget
	if err := c.Do(http.MethodGet, "/account/budget/get", nil, &budget); err != nil {
		return KeyAudit{}, err
	}
	return KeyAudit{Keys: keyList.Items, Budget: budget}, nil
}

func allowPaymentAction(scopes []string) bool {
	for _, scope := range scopes {
		if scope == "payments.write" {
			return true
		}
	}
	return false
}

func verifyWebhook(secret, signature string, payload []byte) bool {
	h := hmac.New(sha256.New, []byte(secret))
	h.Write(payload)
	expected := hex.EncodeToString(h.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(signature))
}
