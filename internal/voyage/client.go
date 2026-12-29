// Package voyage is a client for the Voyage AI embeddings API.
package voyage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const Model = "voyage-4"

const Dimensions = 1024

type InputType string

const (
	Query    InputType = "query"
	Document InputType = "document"
)

var ErrNotConfigured = errors.New("voyage: API key not configured")

type EmbedFunc func(ctx context.Context, kind InputType, texts []string) ([][]float32, error)

type Client struct {
	URL     string
	Backoff time.Duration

	apiKey string
	http   *http.Client
}

func New(apiKey string) *Client {
	return &Client{
		URL:     "https://api.voyageai.com/v1/embeddings",
		Backoff: time.Second,
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

const maxRetries = 3

type request struct {
	Input           []string  `json:"input"`
	Model           string    `json:"model"`
	InputType       InputType `json:"input_type"`
	OutputDimension int       `json:"output_dimension"`
}

type response struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
}

// Embed returns one vector per text, in input order. Texts may be personal
// (resumes), so errors never carry the input, the vectors or the response body.
func (c *Client) Embed(ctx context.Context, kind InputType, texts []string) ([][]float32, error) {
	if c.apiKey == "" {
		return nil, ErrNotConfigured
	}
	body, err := json.Marshal(request{
		Input:           texts,
		Model:           Model,
		InputType:       kind,
		OutputDimension: Dimensions,
	})
	if err != nil {
		return nil, fmt.Errorf("voyage: encode request: %w", err)
	}

	wait := c.Backoff
	for attempt := 0; ; attempt++ {
		vectors, retry, err := c.send(ctx, body, len(texts))
		if !retry || attempt == maxRetries {
			return vectors, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("voyage: %w", ctx.Err())
		case <-time.After(wait):
		}
		wait *= 2
	}
}

// send makes one attempt; retry reports whether another one may succeed.
func (c *Client) send(ctx context.Context, body []byte, want int) (vectors [][]float32, retry bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
	if err != nil {
		return nil, false, fmt.Errorf("voyage: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		// A cancelled caller stops here; the client's own timeout is retried.
		return nil, ctx.Err() == nil, fmt.Errorf("voyage: send request: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode != http.StatusOK {
		retry = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= http.StatusInternalServerError
		return nil, retry, fmt.Errorf("voyage: unexpected status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, ctx.Err() == nil, fmt.Errorf("voyage: read response: %w", err)
	}
	vectors, err = decode(raw, want)
	return vectors, false, err
}

// decode orders the vectors by index and rejects anything but one full-size
// vector per input.
func decode(raw []byte, want int) ([][]float32, error) {
	var out response
	// The json error is dropped on purpose: it can quote the response.
	if json.Unmarshal(raw, &out) != nil {
		return nil, errors.New("voyage: invalid response JSON")
	}
	if len(out.Data) != want {
		return nil, fmt.Errorf("voyage: got %d vectors, want %d", len(out.Data), want)
	}
	vectors := make([][]float32, want)
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= want || vectors[d.Index] != nil {
			return nil, errors.New("voyage: bad or duplicate vector index")
		}
		if len(d.Embedding) != Dimensions {
			return nil, fmt.Errorf("voyage: vector has length %d, want %d", len(d.Embedding), Dimensions)
		}
		vectors[d.Index] = d.Embedding
	}
	return vectors, nil
}
