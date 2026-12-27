WITH current_documents AS (
    SELECT DISTINCT ON (title) id, title, file
    FROM documents
    WHERE effective_from <= current_date
    ORDER BY title, effective_from DESC
), query AS (
    SELECT replace(plainto_tsquery('english', $1)::text, '&', '|')::tsquery AS words, $2::vector AS embedding
), candidates AS (
    SELECT c.id, c.section, c.content, d.title, d.file,
        1 - (e.embedding <=> q.embedding) AS similarity,
        ts_rank_cd(c.search, q.words) AS word_score
    FROM chunks c
    JOIN current_documents d ON d.id = c.document_id
    JOIN embeddings e ON e.chunk_id = c.id AND e.model = $3
    CROSS JOIN query q
), ranked AS (
    SELECT *,
        CASE WHEN $4 <> 'keyword' THEN rank() OVER (ORDER BY similarity DESC) END AS vector_rank,
        CASE WHEN $4 <> 'vector' AND word_score > 0 THEN rank() OVER (ORDER BY word_score DESC) END AS word_rank
    FROM candidates
), scored AS (
    SELECT *, coalesce(1.0 / (60 + vector_rank), 0) + coalesce(1.0 / (60 + word_rank), 0) AS score
    FROM ranked
)
SELECT title, section, file, content, score::float8, similarity::float8
FROM scored
WHERE score > 0
ORDER BY score DESC, similarity DESC
LIMIT $5
