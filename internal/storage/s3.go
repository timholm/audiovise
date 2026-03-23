package storage

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"time"
)

// S3Client uploads and downloads assets to S3-compatible object storage.
type S3Client struct {
	bucket   string
	region   string
	endpoint string
	client   *http.Client
}

// NewS3Client creates a configured S3 client.
// endpoint can be empty (uses AWS default) or point to a compatible service.
func NewS3Client(bucket, region, endpoint string) *S3Client {
	return &S3Client{
		bucket:   bucket,
		region:   region,
		endpoint: endpoint,
		client:   &http.Client{Timeout: 120 * time.Second},
	}
}

// Upload stores data at the given key and returns the public URL.
func (s *S3Client) Upload(ctx context.Context, key string, data []byte, contentType string) (string, error) {
	url := s.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("s3 upload request: %w", err)
	}
	req.Header.Set("Content-Type", contentType)
	req.ContentLength = int64(len(data))

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("s3 upload: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("s3 upload status %d: %s", resp.StatusCode, body)
	}

	return url, nil
}

// Download fetches data at the given key.
func (s *S3Client) Download(ctx context.Context, key string) ([]byte, error) {
	url := s.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("s3 download request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("s3 download: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("s3 object not found: %s", key)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("s3 download status %d", resp.StatusCode)
	}

	return io.ReadAll(resp.Body)
}

// Delete removes an object.
func (s *S3Client) Delete(ctx context.Context, key string) error {
	url := s.objectURL(key)
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, url, nil)
	if err != nil {
		return fmt.Errorf("s3 delete request: %w", err)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("s3 delete: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("s3 delete status %d", resp.StatusCode)
	}
	return nil
}

// s3ListResult is used to parse S3 listing responses.
type s3ListResult struct {
	XMLName  xml.Name `xml:"ListBucketResult"`
	Contents []struct {
		Key string `xml:"Key"`
	} `xml:"Contents"`
}

// List returns all object keys with a given prefix.
func (s *S3Client) List(ctx context.Context, prefix string) ([]string, error) {
	url := fmt.Sprintf("%s?prefix=%s", s.bucketURL(), prefix)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("s3 list: %w", err)
	}
	defer resp.Body.Close()

	var result s3ListResult
	if err := xml.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("s3 list parse: %w", err)
	}

	keys := make([]string, 0, len(result.Contents))
	for _, c := range result.Contents {
		keys = append(keys, c.Key)
	}
	return keys, nil
}

func (s *S3Client) bucketURL() string {
	if s.endpoint != "" {
		return fmt.Sprintf("%s/%s", s.endpoint, s.bucket)
	}
	return fmt.Sprintf("https://%s.s3.%s.amazonaws.com", s.bucket, s.region)
}

func (s *S3Client) objectURL(key string) string {
	return fmt.Sprintf("%s/%s", s.bucketURL(), key)
}
