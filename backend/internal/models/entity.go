
package models

import (
	"encoding/json"
	"time"
)

type Entity struct {
	ID             string          `json:"id"`
	EntityType     string          `json:"entity_type"`
	Name           string          `json:"name"`
	NormalizedName string          `json:"normalized_name"`
	Description    *string         `json:"description,omitempty"`
	Properties     json.RawMessage `json:"properties"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

type EntityMention struct {
	ID          string    `json:"id"`
	EntityID    string    `json:"entity_id"`
	ChunkID     string    `json:"chunk_id"`
	MentionText string    `json:"mention_text"`
	StartOffset *int      `json:"start_offset,omitempty"`
	EndOffset   *int      `json:"end_offset,omitempty"`
	Confidence  *float64  `json:"confidence,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}
