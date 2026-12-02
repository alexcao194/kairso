-- +goose Up
-- Many answers per question (one per person) instead of a single answer stored on the question.
CREATE TABLE project_question_answers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    question_id uuid NOT NULL,
    answer text NOT NULL,
    answered_by_name character varying(150) NOT NULL,
    answered_by_company character varying(150) DEFAULT '' NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT project_question_answers_pkey PRIMARY KEY (id),
    CONSTRAINT project_question_answers_question_id_fkey FOREIGN KEY (question_id) REFERENCES project_questions(id) ON DELETE CASCADE
);
-- One answer per person (name + company, case-insensitive) per question.
CREATE UNIQUE INDEX uq_project_question_answers_person
    ON project_question_answers USING btree (question_id, lower(answered_by_name), lower(answered_by_company));
CREATE INDEX idx_project_question_answers_question ON project_question_answers USING btree (question_id, created_at);

INSERT INTO project_question_answers (question_id, answer, answered_by_name, answered_by_company, created_at)
SELECT id, answer, COALESCE(answered_by_name, ''), COALESCE(answered_by_company, ''), COALESCE(answered_at, now())
FROM project_questions
WHERE answer IS NOT NULL;

ALTER TABLE project_questions
    DROP COLUMN answer,
    DROP COLUMN answered_by_name,
    DROP COLUMN answered_by_company,
    DROP COLUMN answered_at;

-- +goose Down
ALTER TABLE project_questions
    ADD COLUMN answer text,
    ADD COLUMN answered_by_name character varying(150),
    ADD COLUMN answered_by_company character varying(150),
    ADD COLUMN answered_at timestamp with time zone;
UPDATE project_questions q
SET answer = a.answer, answered_by_name = a.answered_by_name, answered_by_company = a.answered_by_company, answered_at = a.created_at
FROM (
    SELECT DISTINCT ON (question_id) * FROM project_question_answers ORDER BY question_id, created_at
) a
WHERE a.question_id = q.id;
DROP TABLE IF EXISTS project_question_answers;
