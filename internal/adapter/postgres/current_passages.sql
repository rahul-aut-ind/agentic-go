WITH current_documents AS (
    SELECT DISTINCT ON (title) id, title, file
    FROM documents
    WHERE effective_from <= current_date
    ORDER BY title, effective_from DESC
)
SELECT d.title, c.section, d.file, c.content, 0::float8, 0::float8
FROM chunks c
JOIN current_documents d ON d.id = c.document_id
ORDER BY d.title, c.id
