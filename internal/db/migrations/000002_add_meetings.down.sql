DROP TABLE IF EXISTS meeting_summaries CASCADE;
DROP SEQUENCE IF EXISTS meeting_summaries_id_seq;

DROP TABLE IF EXISTS meeting_transcripts CASCADE;
DROP SEQUENCE IF EXISTS meeting_transcripts_id_seq;

DROP TABLE IF EXISTS meetings CASCADE;
DROP SEQUENCE IF EXISTS meetings_id_seq;

COMMIT;