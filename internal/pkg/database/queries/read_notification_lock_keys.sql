SELECT DISTINCT hashtextextended('bnn-notifications:' || id::text, 0) AS key
FROM unnest($1::uuid[]) ids(id)
ORDER BY key;
