CREATE TABLE IF NOT EXISTS registry."organization" (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    kind VARCHAR(30) NOT NULL,

    name VARCHAR(255) NOT NULL,
    acronym VARCHAR(60),
    description TEXT,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ,
    deleted_at TIMESTAMPTZ,

    CONSTRAINT organization_kind_check
        CHECK (kind IN (
            'university',
            'research_center',
            'institute',
            'college',
            'other'
        ))
);
