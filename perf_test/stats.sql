SELECT calls,
       round(total_exec_time) AS total_ms,
       round(mean_exec_time::numeric, 3) AS mean_ms,
       round(100 * total_exec_time / sum(total_exec_time) OVER ()) AS percent,
       left(regexp_replace(query, '\s+', ' ', 'g'), 90) AS query
FROM pg_stat_statements
WHERE userid IN ('bnn_auth'::regrole, 'bnn_notes'::regrole)
ORDER BY total_exec_time DESC
LIMIT 8;
