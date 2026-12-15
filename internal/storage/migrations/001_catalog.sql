CREATE TABLE sync_runs (
    account_id INTEGER NOT NULL CHECK (account_id > 0),
    run_id TEXT NOT NULL CHECK (length(run_id) > 0),
    observed_at TEXT NOT NULL,
    observation_day TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('complete', 'partial', 'failed')),
    payload_hash TEXT NOT NULL,
    PRIMARY KEY (account_id, run_id)
) STRICT;

CREATE INDEX runs_by_day ON sync_runs(account_id, observation_day, status, observed_at);

CREATE TABLE courses (
    account_id INTEGER NOT NULL,
    course_id INTEGER NOT NULL CHECK (course_id > 0),
    language TEXT NOT NULL CHECK (length(language) > 0),
    first_seen_at TEXT NOT NULL,
    PRIMARY KEY (account_id, course_id)
) STRICT;

CREATE TABLE lessons (
    account_id INTEGER NOT NULL,
    lesson_id INTEGER NOT NULL CHECK (lesson_id > 0),
    first_seen_at TEXT NOT NULL,
    PRIMARY KEY (account_id, lesson_id)
) STRICT;

CREATE TABLE course_observations (
    account_id INTEGER NOT NULL,
    run_id TEXT NOT NULL,
    course_id INTEGER NOT NULL,
    title TEXT NOT NULL,
    visibility TEXT,
    level TEXT,
    remote_date TEXT,
    PRIMARY KEY (account_id, run_id, course_id),
    FOREIGN KEY (account_id, run_id) REFERENCES sync_runs,
    FOREIGN KEY (account_id, course_id) REFERENCES courses
) STRICT;

CREATE TABLE lesson_observations (
    account_id INTEGER NOT NULL,
    run_id TEXT NOT NULL,
    course_id INTEGER NOT NULL,
    lesson_id INTEGER NOT NULL,
    title TEXT NOT NULL,
    visibility TEXT,
    views INTEGER CHECK (views >= 0),
    remote_date TEXT,
    PRIMARY KEY (account_id, run_id, lesson_id),
    FOREIGN KEY (account_id, run_id, course_id) REFERENCES course_observations,
    FOREIGN KEY (account_id, lesson_id) REFERENCES lessons
) STRICT;

CREATE INDEX lesson_history ON lesson_observations(account_id, lesson_id, run_id);
