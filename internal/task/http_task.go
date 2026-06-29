package task

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type httpTask struct {
	url     string
	method  string
	headers map[string]string
	body    string
}

func NewHTTPTask(config map[string]any) (Handler, error) {
	url, _ := config["url"].(string)
	if url == "" {
		return nil, fmt.Errorf("http task requires 'url' in config")
	}
	method, _ := config["method"].(string)
	if method == "" {
		method = "GET"
	}
	headers := make(map[string]string)
	if h, ok := config["headers"].(map[string]any); ok {
		for k, v := range h {
			headers[k] = fmt.Sprintf("%v", v)
		}
	}
	body, _ := config["body"].(string)
	return &httpTask{url: url, method: method, headers: headers, body: body}, nil
}

func (t *httpTask) Execute(ctx TaskContext) TaskResult {
	var bodyReader io.Reader
	if t.body != "" {
		bodyReader = strings.NewReader(t.body)
	}

	req, err := http.NewRequestWithContext(ctx.Ctx, t.method, t.url, bodyReader)
	if err != nil {
		return TaskResult{Error: fmt.Errorf("failed to build request: %w", err)}
	}

	// Deterministic idempotency key: same task+attempt always produces same key
	idemKey := fmt.Sprintf("%x", sha256.Sum256([]byte(
		fmt.Sprintf("%s:%s:%d", ctx.ExecutionID, ctx.TaskID, ctx.Attempt),
	)))
	req.Header.Set("Idempotency-Key", idemKey)

	for k, v := range t.headers {
		req.Header.Set(k, v)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return TaskResult{Error: fmt.Errorf("request failed: %w", err)}
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return TaskResult{Error: fmt.Errorf("failed to read response body: %w", err)}
	}

	respHeaders := make(map[string]string, len(resp.Header))
	for k := range resp.Header {
		respHeaders[k] = resp.Header.Get(k)
	}

	output := map[string]any{
		"status_code": resp.StatusCode,
		"body":        string(respBody),
		"headers":     respHeaders,
	}

	if resp.StatusCode >= 400 {
		return TaskResult{
			Output: output,
			Error:  fmt.Errorf("http task failed with status %d", resp.StatusCode),
		}
	}

	return TaskResult{Output: output}
}
