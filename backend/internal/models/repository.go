
package models

import "time"

type Repository struct {
	ID            string     `json:"id"`
	Provider      string     `json:"provider"`
	ExternalID    string     `json:"external_id"`
	FullName      string     `json:"full_name"`
	URL           string     `json:"url"`
	DefaultBranch *string    `json:"default_branch,omitempty"`
	LastSyncedAt  *time.Time `json:"last_synced_at,omitempty"`
	SyncCursor    *string    `json:"sync_cursor,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}
