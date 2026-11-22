ALTER TABLE IF EXISTS registry."course" ADD COLUMN IF NOT EXISTS modality TEXT
    CONSTRAINT course_modality_check
    CHECK (modality IN ('BACHARELADO', 'LICENCIATURA', 'TECNOLOGIA'));
ALTER TABLE IF EXISTS registry."course" ADD CONSTRAINT course_modality_undergraduate_check
    CHECK (
        (degree_level = 'UNDERGRADUATE' AND modality IS NOT NULL)
        OR (degree_level <> 'UNDERGRADUATE' AND modality IS NULL)
    );
