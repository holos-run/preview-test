CREATE TABLE visits (at timestamptz NOT NULL DEFAULT now(), commit text NOT NULL);
CREATE TABLE heartbeats (note text, at timestamptz NOT NULL DEFAULT now(), commit text NOT NULL);
