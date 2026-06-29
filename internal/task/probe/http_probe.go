package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type httpProbe struct {
	url string
}

func newHTTPProbe(config map[string]any) (*httpProbe, error) {
	url, _ := config["url"].(string)
	if url == "" {
		return nil, fmt.Errorf("http probe requires 'url' in config")
	}
	return &httpProbe{url: url}, nil
}

func (p *httpProbe) Check(ctx context.Context) (map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("http probe request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var result map[string]any
	if err := json.Unmarshal(body, &result); err != nil {
		// Non-JSON response — return raw body and status
		return map[string]any{
			"status_code": resp.StatusCode,
			"body":        string(body),
		}, nil
	}

	result["status_code"] = resp.StatusCode
	return result, nil
}
