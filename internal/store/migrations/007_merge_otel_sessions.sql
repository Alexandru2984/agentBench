-- Metric and log signals of one exporter now share one session row.
UPDATE usage_events e SET session_id=l.id
FROM agent_sessions m JOIN agent_sessions l ON l.user_id=m.user_id AND l.external_id=m.external_id AND l.source=regexp_replace(m.source,'-otel-metrics$','-otel-logs')
WHERE m.source LIKE '%-otel-metrics' AND e.session_id=m.id;

DELETE FROM agent_sessions m WHERE m.source LIKE '%-otel-metrics' AND EXISTS (
    SELECT 1 FROM agent_sessions l WHERE l.user_id=m.user_id AND l.external_id=m.external_id AND l.source=regexp_replace(m.source,'-otel-metrics$','-otel-logs')
);

UPDATE agent_sessions SET source=regexp_replace(source,'-otel-(metrics|logs)$','-otel') WHERE source ~ '-otel-(metrics|logs)$';
