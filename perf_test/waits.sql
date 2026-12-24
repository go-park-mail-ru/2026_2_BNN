-- Чем заняты соединения сервиса notes: 150 замеров с шагом 50 мс.
CREATE TEMP TABLE waits (event text);
DO $$
BEGIN
    FOR i IN 1..150 LOOP
        PERFORM pg_stat_clear_snapshot();
        INSERT INTO waits
        SELECT CASE WHEN state = 'active' THEN coalesce(wait_event_type || ':' || wait_event, 'CPU') ELSE state END
        FROM pg_stat_activity
        WHERE usename = 'bnn_notes' AND query NOT ILIKE 'listen%';
        PERFORM pg_sleep(0.05);
    END LOOP;
END $$;
SELECT event, round(count(*) / 150.0, 1) AS avg_connections
FROM waits
GROUP BY event
HAVING count(*) >= 15
ORDER BY 2 DESC;
