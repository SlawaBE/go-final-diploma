-- Встреча
CREATE SEQUENCE IF NOT EXISTS meetings_id_seq AS BIGINT;

CREATE TABLE IF NOT EXISTS meetings (
    id                BIGINT          PRIMARY KEY DEFAULT nextval('meetings_id_seq'),
    user_id           BIGINT          NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    title             VARCHAR(500)    NOT NULL DEFAULT 'Без названия',
    description       TEXT,

    audio_key         TEXT            NOT NULL,
    audio_size_bytes  BIGINT,
    audio_duration_s  INTEGER,

    status            VARCHAR(20)     NOT NULL DEFAULT 'created',
    error_message     TEXT,

    created_at        TIMESTAMPTZ     NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ     NOT NULL DEFAULT now(),

    CONSTRAINT meetings_status_chk
        CHECK (status IN ('created','processing','transcribed','summarized','completed','failed'))
);

CREATE INDEX IF NOT EXISTS idx_meetings_user_created
    ON meetings (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_meetings_status
    ON meetings (status)
    WHERE status IN ('created','processing','transcribed','summarized');

ALTER SEQUENCE meetings_id_seq OWNED BY meetings.id;

-- транскрипт
CREATE SEQUENCE IF NOT EXISTS meeting_transcripts_id_seq AS BIGINT;

CREATE TABLE IF NOT EXISTS meeting_transcripts (
    id            BIGINT        PRIMARY KEY DEFAULT nextval('meeting_transcripts_id_seq'),
    meeting_id    BIGINT        NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    full_text     TEXT          NOT NULL,
    created_at    TIMESTAMPTZ   NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_transcripts_meeting
    ON meeting_transcripts (meeting_id);

ALTER SEQUENCE meeting_transcripts_id_seq OWNED BY meeting_transcripts.id;

-- саммари
CREATE SEQUENCE IF NOT EXISTS meeting_summaries_id_seq AS BIGINT;

CREATE TABLE IF NOT EXISTS meeting_summaries (
    id            BIGINT        PRIMARY KEY DEFAULT nextval('meeting_summaries_id_seq'),
    meeting_id    BIGINT        NOT NULL REFERENCES meetings(id) ON DELETE CASCADE,
    summary       TEXT          NOT NULL,
    created_at    TIMESTAMPTZ   NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_summaries_meeting
    ON meeting_summaries (meeting_id);

ALTER SEQUENCE meeting_summaries_id_seq OWNED BY meeting_summaries.id;
