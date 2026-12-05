
package models

import (
	"encoding/json"
	"time"
)

type Document struct {
	ID              string          `json:"id"`
	RepositoryID    *string         `json:"repository_id,omitempty"`
	SourceProvider  string          `json:"source_provider"`
	SourceType      string          `json:"source_type"`
	ExternalID      string          `json:"external_id"`
	Title           *string         `json:"title,omitempty"`
	URL             *string         `json:"url,omitempty"`
	Body            string          `json:"body"`
	ContentHash     *string         `json:"content_hash,omitempty"`
	AuthorLogin     *string         `json:"author_login,omitempty"`
	SourceCreatedAt *time.Time      `json:"source_created_at,omitempty"`
	SourceUpdatedAt *time.Time      `json:"source_updated_at,omitempty"`
	Metadata        json.RawMessage `json:"metadata"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type Chunk struct {
	ID         string          `json:"id"`
	DocumentID string          `json:"document_id"`
	ChunkIndex int             `json:"chunk_index"`
	Content    string          `json:"content"`
	TokenCount *int            `json:"token_count,omitempty"`
	Metadata   json.RawMessage `json:"metadata"`
	CreatedAt  time.Time       `json:"created_at"`
}
