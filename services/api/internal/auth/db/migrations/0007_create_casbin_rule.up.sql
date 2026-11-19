-- ptype: 'p'=policy, 'g'=grouping; v0=userID, v1=role
CREATE TABLE IF NOT EXISTS auth.casbin_rule (
    id INTEGER GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ptype TEXT NOT NULL,
    v0 TEXT NOT NULL,
    v1 TEXT NOT NULL,
    v2 TEXT NOT NULL,
    v3 TEXT NOT NULL,
    v4 TEXT NOT NULL,
    v5 TEXT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS uk_casbin_rule
    ON auth.casbin_rule (ptype, v0, v1, v2, v3, v4, v5);
