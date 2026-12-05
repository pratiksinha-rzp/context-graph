
package models

import (
	"encoding/json"
	"time"
)

type Relationship struct {
	ID             string          `json:"id"`
	SourceEntityID string          `json:"source_entity_id"`
	TargetEntityID string          `json:"target_entity_id"`
	RelationType   string          `json:"relation_type"`
	Description    *string         `json:"description,omitempty"`
	Confidence     *float64        `json:"confidence,omitempty"`
	Properties     json.RawMessage `json:"properties"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}
