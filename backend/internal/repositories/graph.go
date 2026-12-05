package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrEntityNotFound  = errors.New("entity not found in repository")
	ErrInvalidMaxDepth = errors.New("max depth must be between 1 and 5")
)

const (
	DefaultGraphDepth = 2
	MaxGraphDepth     = 5
)

type GraphEntity struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	EntityType string `json:"entity_type"`
}

type GraphCallSite struct {
	SourceFile     string `json:"source_file"`
	TargetFile     string `json:"target_file"`
	Line           int    `json:"line"`
	StartOffset    int    `json:"start_offset"`
	EndOffset      int    `json:"end_offset"`
	ResolutionType string `json:"resolution_type"`
}

type GraphDependency struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	EntityType         string            `json:"entity_type"`
	ExternalImportPath string            `json:"external_import_path,omitempty"`
	Depth              int               `json:"depth"`
	CallSites          []GraphCallSite   `json:"call_sites"`
	Dependencies       []GraphDependency `json:"dependencies"`
}

type GraphDependencies struct {
	Entity       GraphEntity       `json:"entity"`
	MaxDepth     int               `json:"max_depth"`
	Dependencies []GraphDependency `json:"dependencies"`
}

// Internal BFS node.
// Pointer-based nodes allow us to safely build a nested tree.
type traversalNode struct {
	dependency GraphDependency
	children   []*traversalNode
}

type traversalQueueItem struct {
	node  *traversalNode
	depth int
	path  map[string]struct{}
}

// GetEntityDependencies preserves the existing direct-dependency API.
// Existing callers continue to work with depth 1.
func GetEntityDependencies(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryID string,
	entityID string,
) (*GraphDependencies, error) {
	return GetEntityDependencyTree(
		ctx,
		db,
		repositoryID,
		entityID,
		1,
		true,
	)
}

// GetEntityDependencyTree builds a nested dependency tree using BFS.
// Dependencies are fetched in batches, one query per BFS level.
func GetEntityDependencyTree(
	ctx context.Context,
	db *pgxpool.Pool,
	repositoryID string,
	entityID string,
	maxDepth int,
	includeExternal bool,
) (*GraphDependencies, error) {
	if maxDepth < 1 || maxDepth > MaxGraphDepth {
		return nil, fmt.Errorf(
			"%w: received %d",
			ErrInvalidMaxDepth,
			maxDepth,
		)
	}

	result := &GraphDependencies{
		MaxDepth:     maxDepth,
		Dependencies: []GraphDependency{},
	}

	// Verify the root entity belongs to the requested repository.
	var repositoryName string

	err := db.QueryRow(ctx, `
		SELECT
			e.id,
			e.name,
			e.entity_type,
			repo.full_name
		FROM entities e
		JOIN repositories repo
			ON repo.full_name = e.properties->>'repository'
		WHERE repo.id = $1
		  AND e.id = $2
	`,
		repositoryID,
		entityID,
	).Scan(
		&result.Entity.ID,
		&result.Entity.Name,
		&result.Entity.EntityType,
		&repositoryName,
	)

	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf(
				"%w: %s",
				ErrEntityNotFound,
				entityID,
			)
		}

		return nil, fmt.Errorf(
			"failed to fetch source entity: %w",
			err,
		)
	}

	// Root of the traversal tree.
	root := &traversalNode{
		dependency: GraphDependency{
			ID:           result.Entity.ID,
			Name:         result.Entity.Name,
			EntityType:   result.Entity.EntityType,
			Dependencies: []GraphDependency{},
		},
	}

	// Initialize BFS queue.
	rootPath := map[string]struct{}{
		entityID: {},
	}

	queue := []traversalQueueItem{
		{
			node:  root,
			depth: 0,
			path:  rootPath,
		},
	}

	// Breadth-First Search, processing one depth level at a time.
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf(
				"graph traversal cancelled: %w",
				err,
			)
		}

		// All items in this batch have the same depth.
		currentDepth := queue[0].depth

		levelEnd := 0
		for levelEnd < len(queue) &&
			queue[levelEnd].depth == currentDepth {
			levelEnd++
		}

		currentLevel := queue[:levelEnd]
		queue = queue[levelEnd:]

		// Stop expanding nodes at the configured depth.
		if currentDepth >= maxDepth {
			continue
		}

		// Collect unique source entity IDs for this level.
		// The same entity may appear in multiple branches.
		sourceIDs := make([]string, 0, len(currentLevel))
		seenSourceIDs := make(map[string]struct{}, len(currentLevel))

		for _, current := range currentLevel {
			sourceID := current.node.dependency.ID

			if _, exists := seenSourceIDs[sourceID]; exists {
				continue
			}

			seenSourceIDs[sourceID] = struct{}{}
			sourceIDs = append(sourceIDs, sourceID)
		}

		// Fetch dependencies for the entire level in one query.
		dependenciesBySource, err := fetchDependenciesBatch(
			ctx,
			db,
			sourceIDs,
			repositoryName,
			includeExternal,
		)

		if err != nil {
			return nil, err
		}

		// Attach fetched dependencies to their respective tree nodes.
		for _, current := range currentLevel {
			sourceID := current.node.dependency.ID
			dependencies := dependenciesBySource[sourceID]

			for _, dependency := range dependencies {
				nextDepth := current.depth + 1

				dependency.Depth = nextDepth
				dependency.Dependencies = []GraphDependency{}

				child := &traversalNode{
					dependency: dependency,
				}

				current.node.children = append(
					current.node.children,
					child,
				)

				// External dependencies are leaf nodes.
				if isExternalEntity(dependency.EntityType) {
					continue
				}

				// Prevent cycles within the current traversal path.
				if _, exists := current.path[dependency.ID]; exists {
					continue
				}

				// Copy the current path for this branch.
				nextPath := make(map[string]struct{}, len(current.path)+1)

				for id := range current.path {
					nextPath[id] = struct{}{}
				}

				nextPath[dependency.ID] = struct{}{}

				queue = append(queue, traversalQueueItem{
					node:  child,
					depth: nextDepth,
					path:  nextPath,
				})
			}
		}
	}

	// Convert internal pointer-based nodes into response models.
	for _, child := range root.children {
		result.Dependencies = append(
			result.Dependencies,
			buildDependencyTree(child),
		)
	}

	return result, nil
}

// fetchDependenciesBatch retrieves outgoing call relationships
// for multiple source entities in one database query.
//
// Returns dependencies grouped by their source entity ID.
func fetchDependenciesBatch(
	ctx context.Context,
	db *pgxpool.Pool,
	entityIDs []string,
	repositoryName string,
	includeExternal bool,
) (map[string][]GraphDependency, error) {
	dependenciesBySource := make(map[string][]GraphDependency, len(entityIDs))

	if len(entityIDs) == 0 {
		return dependenciesBySource, nil
	}

	rows, err := db.Query(ctx, `
		SELECT
			relationship.source_entity_id::text,
			target.id,
			target.name,
			target.entity_type,
			COALESCE(
				target.properties->>'external_import_path',
				''
			),
			COALESCE(
				relationship.properties->'call_sites',
				'[]'::jsonb
			)
		FROM unnest($1::text[]) AS source_ids(id)
		JOIN relationships relationship
			ON relationship.source_entity_id = source_ids.id::uuid
		JOIN entities target
			ON target.id = relationship.target_entity_id
		WHERE relationship.relation_type = 'calls'
		  AND (
				(
					target.entity_type LIKE 'external_%'
					AND $3 = TRUE
				)
				OR
				(
					target.entity_type NOT LIKE 'external_%'
					AND target.properties->>'repository' = $2
				)
		  )
		ORDER BY
			relationship.source_entity_id,
			target.entity_type,
			target.name
	`,
		entityIDs,
		repositoryName,
		includeExternal,
	)

	if err != nil {
		return nil, fmt.Errorf(
			"failed to fetch dependencies batch: %w",
			err,
		)
	}
	defer rows.Close()

	for rows.Next() {
		var sourceID string
		var dependency GraphDependency
		var callSitesJSON []byte

		if err := rows.Scan(
			&sourceID,
			&dependency.ID,
			&dependency.Name,
			&dependency.EntityType,
			&dependency.ExternalImportPath,
			&callSitesJSON,
		); err != nil {
			return nil, fmt.Errorf(
				"failed to scan dependency: %w",
				err,
			)
		}

		dependency.CallSites = []GraphCallSite{}
		dependency.Dependencies = []GraphDependency{}

		if err := json.Unmarshal(
			callSitesJSON,
			&dependency.CallSites,
		); err != nil {
			return nil, fmt.Errorf(
				"failed to decode call sites: %w",
				err,
			)
		}

		dependenciesBySource[sourceID] = append(
			dependenciesBySource[sourceID],
			dependency,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"failed while reading dependencies: %w",
			err,
		)
	}

	return dependenciesBySource, nil
}

// buildDependencyTree recursively converts internal nodes
// into the public nested response structure.
func buildDependencyTree(node *traversalNode) GraphDependency {
	dependency := node.dependency

	dependency.Dependencies = []GraphDependency{}

	for _, child := range node.children {
		dependency.Dependencies = append(
			dependency.Dependencies,
			buildDependencyTree(child),
		)
	}

	return dependency
}

func isExternalEntity(entityType string) bool {
	return strings.HasPrefix(entityType, "external_")
}
