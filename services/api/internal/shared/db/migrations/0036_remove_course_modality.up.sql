ALTER TABLE IF EXISTS registry."course" DROP CONSTRAINT IF EXISTS course_modality_undergraduate_check;
ALTER TABLE IF EXISTS registry."course" DROP CONSTRAINT IF EXISTS course_modality_check;
ALTER TABLE IF EXISTS registry."course" DROP COLUMN IF EXISTS modality;
