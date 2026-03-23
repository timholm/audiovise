// Package sdk provides a Go client for the AudioVise API.
package sdk

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Client is the AudioVise API client.
type Client struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

// NewClient creates a new AudioVise SDK client.
func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// SubmitJob creates a new audio generation job.
func (c *Client) SubmitJob(ctx context.Context, req *SubmitRequest) (*Job, error) {
	var job Job
	if err := c.post(ctx, "/api/v1/jobs", req, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

// GetJob retrieves the current state of a job.
func (c *Client) GetJob(ctx context.Context, jobID string) (*Job, error) {
	var job Job
	if err := c.get(ctx, "/api/v1/jobs/"+jobID, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

// ListJobs retrieves jobs for a project with pagination.
func (c *Client) ListJobs(ctx context.Context, projectID string, offset, limit int) (*JobListResponse, error) {
	var resp JobListResponse
	path := fmt.Sprintf("/api/v1/projects/%s/jobs?offset=%d&limit=%d", projectID, offset, limit)
	if err := c.get(ctx, path, &resp); err != nil {
		return nil, err
	}
	return &resp, nil
}

// CancelJob cancels a pending or processing job.
func (c *Client) CancelJob(ctx context.Context, jobID string) error {
	return c.delete(ctx, "/api/v1/jobs/"+jobID)
}

// GetUsage retrieves usage for a project in a time range.
func (c *Client) GetUsage(ctx context.Context, projectID string, from, to time.Time) (*ProjectUsage, error) {
	var usage ProjectUsage
	params := url.Values{}
	params.Set("from", from.Format(time.RFC3339))
	params.Set("to", to.Format(time.RFC3339))
	path := fmt.Sprintf("/api/v1/projects/%s/usage?%s", projectID, params.Encode())
	if err := c.get(ctx, path, &usage); err != nil {
		return nil, err
	}
	return &usage, nil
}

// WaitForJob polls until the job reaches a terminal state or the context is cancelled.
func (c *Client) WaitForJob(ctx context.Context, jobID string, pollInterval time.Duration) (*Job, error) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ticker.C:
			job, err := c.GetJob(ctx, jobID)
			if err != nil {
				return nil, err
			}
			if job.Status == StatusCompleted || job.Status == StatusFailed {
				return job, nil
			}
		}
	}
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, out)
}

func (c *Client) post(ctx context.Context, path string, body, out any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	return c.do(req, out)
}

func (c *Client) delete(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	return c.do(req, nil)
}

func (c *Client) do(req *http.Request, out any) error {
	req.Header.Set("X-API-Key", c.apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}

	if resp.StatusCode >= 400 {
		var errResp ErrorResponse
		if json.Unmarshal(body, &errResp) == nil && errResp.Error != "" {
			return fmt.Errorf("API error %s: %s", strconv.Itoa(resp.StatusCode), errResp.Error)
		}
		return fmt.Errorf("API error: status %d", resp.StatusCode)
	}

	if out != nil && len(body) > 0 {
		return json.Unmarshal(body, out)
	}
	return nil
}
