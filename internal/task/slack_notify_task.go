package task

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type slackNotifyTask struct {
	webhookURL string
	message    string
	channel    string
	username   string
}

func NewSlackNotifyTask(config map[string]any) (Handler, error) {
	webhookURL, _ := config["webhook_url"].(string)
	if webhookURL == "" {
		return nil, fmt.Errorf("slack_notify task requires 'webhook_url' in config")
	}
	message, _ := config["message"].(string)
	if message == "" {
		return nil, fmt.Errorf("slack_notify task requires 'message' in config")
	}
	channel, _ := config["channel"].(string)
	username, _ := config["username"].(string)
	return &slackNotifyTask{
		webhookURL: webhookURL,
		message:    message,
		channel:    channel,
		username:   username,
	}, nil
}

func (t *slackNotifyTask) Execute(ctx TaskContext) TaskResult {
	payload := map[string]any{"text": t.message}
	if t.channel != "" {
		payload["channel"] = t.channel
	}
	if t.username != "" {
		payload["username"] = t.username
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return TaskResult{Error: fmt.Errorf("failed to marshal slack payload: %w", err)}
	}

	req, err := http.NewRequestWithContext(ctx.Ctx, http.MethodPost, t.webhookURL, bytes.NewReader(body))
	if err != nil {
		return TaskResult{Error: err}
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return TaskResult{Error: fmt.Errorf("slack webhook request failed: %w", err)}
	}
	defer resp.Body.Close()
	io.ReadAll(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return TaskResult{
			Output: map[string]any{"delivered": false, "status_code": resp.StatusCode},
			Error:  fmt.Errorf("slack webhook returned status %d", resp.StatusCode),
		}
	}

	return TaskResult{
		Output: map[string]any{
			"delivered":   true,
			"status_code": resp.StatusCode,
		},
	}
}
