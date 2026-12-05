package github

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	baseURL = "https://api.github.com"
)

// Client communicates with the GitHub REST API.
type Client struct {
	httpClient *http.Client
	token      string
}

// NewClient creates a new GitHub API client.
func NewClient() (*Client, error) {
	token := strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))

	if token == "" {
		return nil, fmt.Errorf("GITHUB_TOKEN environment variable is not set")
	}

	return &Client{
		httpClient: &http.Client{
			Timeout: 15 * time.Second,
		},
		token: token,
	}, nil
}

// Repository represents a GitHub repository.
type Repository struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	FullName      string `json:"full_name"`
	HTMLURL       string `json:"html_url"`
	DefaultBranch string `json:"default_branch"`
	Description   string `json:"description"`
	Private       bool   `json:"private"`
}

// GetRepositories fetches repositories accessible to the authenticated user.
func (c *Client) GetRepositories() ([]Repository, error) {
	req, err := http.NewRequest(
		http.MethodGet,
		baseURL+"/user/repos?per_page=100&sort=updated",
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create GitHub request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GitHub API request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status: %s", resp.Status)
	}

	var repos []Repository

	if err := json.NewDecoder(resp.Body).Decode(&repos); err != nil {
		return nil, fmt.Errorf("failed to decode GitHub response: %w", err)
	}

	return repos, nil
}

// Content represents an item returned by the GitHub Contents API.
type Content struct {
	Name        string  `json:"name"`
	Path        string  `json:"path"`
	Type        string  `json:"type"`
	DownloadURL *string `json:"download_url"`
	HTMLURL     string  `json:"html_url"`
}

// GetRepositoryContents fetches the contents of a repository directory.
func (c *Client) GetRepositoryContents(owner, repo, filePath string) ([]Content, error) {
	endpoint := fmt.Sprintf(
		"%s/repos/%s/%s/contents/%s",
		baseURL,
		owner,
		repo,
		filePath,
	)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch repository contents: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned status: %s", resp.Status)
	}

	var contents []Content

	if err := json.NewDecoder(resp.Body).Decode(&contents); err != nil {
		return nil, fmt.Errorf("failed to decode repository contents: %w", err)
	}

	return contents, nil
}

// FileContent represents file metadata returned by the Contents API.
type FileContent struct {
	Name        string  `json:"name"`
	Path        string  `json:"path"`
	Type        string  `json:"type"`
	Size        int64   `json:"size"`
	DownloadURL *string `json:"download_url"`
	HTMLURL     string  `json:"html_url"`
}

// GetFileContent fetches a file using its download URL.
func (c *Client) GetFileContent(downloadURL string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create file request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github.raw+json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch file content: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub file request returned status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read file content: %w", err)
	}

	return string(body), nil
}

// TreeResponse represents a recursive GitHub repository tree.
type TreeResponse struct {
	SHA       string     `json:"sha"`
	Truncated bool       `json:"truncated"`
	Tree      []TreeItem `json:"tree"`
}

// TreeItem represents a file or directory in the repository tree.
type TreeItem struct {
	Path string `json:"path"`
	Mode string `json:"mode"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

// GetRepositoryTree fetches the complete repository tree recursively.
func (c *Client) GetRepositoryTree(owner, repo, branch string) (*TreeResponse, error) {
	endpoint := fmt.Sprintf(
		"%s/repos/%s/%s/git/trees/%s?recursive=1",
		baseURL,
		owner,
		repo,
		branch,
	)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create tree request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch repository tree: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub tree API returned status: %s", resp.Status)
	}

	var tree TreeResponse

	if err := json.NewDecoder(resp.Body).Decode(&tree); err != nil {
		return nil, fmt.Errorf("failed to decode repository tree: %w", err)
	}

	return &tree, nil
}

// GetBlobContent fetches a GitHub file using its Git blob SHA.
func (c *Client) GetBlobContent(owner, repo, sha string) (string, error) {
	endpoint := fmt.Sprintf(
		"%s/repos/%s/%s/git/blobs/%s",
		baseURL,
		owner,
		repo,
		sha,
	)

	req, err := http.NewRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return "", fmt.Errorf("failed to create blob request: %w", err)
	}

	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("failed to fetch blob content: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub blob request returned status: %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read blob content: %w", err)
	}

	return string(body), nil
}
