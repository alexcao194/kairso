-- name: CreateProjectQuestion :one
INSERT INTO project_questions (project_id, question, created_by_id)
VALUES (sqlc.arg(project_id), sqlc.arg(question), sqlc.arg(created_by_id))
RETURNING *;

-- name: ListProjectQuestions :many
SELECT *
FROM project_questions
WHERE project_id = sqlc.arg(project_id) AND deleted_at IS NULL
ORDER BY created_at DESC;

-- name: GetProjectQuestionByID :one
SELECT *
FROM project_questions
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- name: UpdateProjectQuestionText :one
UPDATE project_questions SET question = sqlc.arg(question)
WHERE id = sqlc.arg(id) AND deleted_at IS NULL
RETURNING *;

-- name: ClearProjectQuestionAnswers :exec
DELETE FROM project_question_answers WHERE question_id = sqlc.arg(question_id);

-- name: DeleteProjectQuestionAnswer :one
DELETE FROM project_question_answers WHERE id = sqlc.arg(id)
RETURNING question_id;

-- name: DeleteProjectQuestion :exec
UPDATE project_questions SET deleted_at = NOW()
WHERE id = sqlc.arg(id) AND deleted_at IS NULL;

-- Public answer: one per person (name + company) per question; a repeat by the same person
-- returns no row instead of overwriting the earlier answer.
-- name: AnswerProjectQuestion :one
INSERT INTO project_question_answers (question_id, answer, answered_by_name, answered_by_company)
SELECT q.id, sqlc.arg(answer), sqlc.arg(answered_by_name), sqlc.arg(answered_by_company)
FROM project_questions q
WHERE q.id = sqlc.arg(question_id) AND q.project_id = sqlc.arg(project_id) AND q.deleted_at IS NULL
ON CONFLICT DO NOTHING
RETURNING *;

-- name: ListProjectQuestionAnswers :many
SELECT *
FROM project_question_answers
WHERE question_id = ANY(sqlc.arg(question_ids)::uuid[])
ORDER BY created_at;

-- name: GetProjectQuestionAnswerQuestionID :one
SELECT question_id FROM project_question_answers WHERE id = sqlc.arg(id);
