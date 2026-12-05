
-- ==========================================
-- Context Graph: Initial Database Schema
-- Migration: 001_init_schema.sql
-- ==========================================

-- 1. Repositories
CREATE TABLE repositories (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    provider VARCHAR(30) NOT NULL DEFAULT 'github',
    external_id VARCHAR(255) NOT NULL,
    full_name VARCHAR(255) NOT NULL,
    url TEXT NOT NULL,
    default_branch VARCHAR(255),

    last_synced_at TIMESTAMPTZ,
    sync_cursor TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (provider, external_id)
);

-- 2. Documents
CREATE TABLE documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    repository_id UUID REFERENCES repositories(id) ON DELETE CASCADE,

    source_provider VARCHAR(30) NOT NULL,
    source_type VARCHAR(50) NOT NULL,
    external_id VARCHAR(255) NOT NULL,

    title TEXT,
    url TEXT,
    body TEXT NOT NULL DEFAULT '',
    content_hash VARCHAR(64),

    author_login VARCHAR(255),
    source_created_at TIMESTAMPTZ,
    source_updated_at TIMESTAMPTZ,

    metadata JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (source_provider, source_type, external_id)
);

-- 3. Chunks
CREATE TABLE chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    document_id UUID NOT NULL
        REFERENCES documents(id) ON DELETE CASCADE,

    chunk_index INTEGER NOT NULL,
    content TEXT NOT NULL,
    token_count INTEGER,

    metadata JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (document_id, chunk_index),
    CHECK (chunk_index >= 0),
    CHECK (token_count IS NULL OR token_count >= 0)
);

-- 4. Entities
CREATE TABLE entities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    entity_type VARCHAR(50) NOT NULL,
    name VARCHAR(500) NOT NULL,
    normalized_name VARCHAR(500) NOT NULL,

    description TEXT,
    properties JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (entity_type, normalized_name),
    CHECK (LENGTH(TRIM(name)) > 0),
    CHECK (LENGTH(TRIM(normalized_name)) > 0)
);

-- 5. Relationships
CREATE TABLE relationships (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    source_entity_id UUID NOT NULL
        REFERENCES entities(id) ON DELETE CASCADE,

    target_entity_id UUID NOT NULL
        REFERENCES entities(id) ON DELETE CASCADE,

    relation_type VARCHAR(100) NOT NULL,
    description TEXT,

    confidence NUMERIC(4,3)
        CHECK (confidence >= 0 AND confidence <= 1),

    properties JSONB NOT NULL DEFAULT '{}',

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    UNIQUE (source_entity_id, target_entity_id, relation_type),

    CHECK (source_entity_id <> target_entity_id)
);

-- 6. Entity mentions: links extracted entities
-- to the original document chunks containing evidence.

CREATE TABLE entity_mentions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    entity_id UUID NOT NULL
        REFERENCES entities(id) ON DELETE CASCADE,

    chunk_id UUID NOT NULL
        REFERENCES chunks(id) ON DELETE CASCADE,

    mention_text TEXT NOT NULL,

    start_offset INTEGER,
    end_offset INTEGER,

    confidence NUMERIC(4,3)
        CHECK (confidence >= 0 AND confidence <= 1),

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CHECK (
        start_offset IS NULL
        OR start_offset >= 0
    ),

    CHECK (
        end_offset IS NULL
        OR start_offset IS NULL
        OR end_offset >= start_offset
    )
);

-- ==========================================
-- Indexes
-- ==========================================

CREATE INDEX idx_documents_repository
    ON documents(repository_id);

CREATE INDEX idx_documents_source
    ON documents(source_provider, source_type);

CREATE INDEX idx_chunks_document
    ON chunks(document_id);

CREATE INDEX idx_entities_type
    ON entities(entity_type);

CREATE INDEX idx_entities_name
    ON entities(normalized_name);

CREATE INDEX idx_relationships_source
    ON relationships(source_entity_id);

CREATE INDEX idx_relationships_target
    ON relationships(target_entity_id);

CREATE INDEX idx_entity_mentions_entity
    ON entity_mentions(entity_id);

CREATE INDEX idx_entity_mentions_chunk
    ON entity_mentions(chunk_id);

CREATE INDEX idx_documents_metadata
    ON documents USING GIN(metadata);

-- ==========================================
-- Migration complete
-- ==========================================
