-- Core schema for the hospital middleware.
-- Every row that carries patient data is anchored to a hospital so that
-- tenant isolation can be enforced by the query itself, not by convention.

CREATE TABLE IF NOT EXISTS hospitals (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        VARCHAR(64)  NOT NULL,
    name_th     VARCHAR(255) NOT NULL DEFAULT '',
    name_en     VARCHAR(255) NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT hospitals_code_key UNIQUE (code)
);

CREATE TABLE IF NOT EXISTS staffs (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id   UUID         NOT NULL REFERENCES hospitals (id) ON DELETE CASCADE,
    username      VARCHAR(128) NOT NULL,
    password_hash TEXT         NOT NULL,
    created_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ  NOT NULL DEFAULT now(),
    -- Usernames are unique per hospital, so the same person name may exist in
    -- two hospitals; login therefore always requires (username, hospital).
    CONSTRAINT staffs_hospital_username_key UNIQUE (hospital_id, username)
);

CREATE TABLE IF NOT EXISTS patients (
    id             UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    hospital_id    UUID         NOT NULL REFERENCES hospitals (id) ON DELETE CASCADE,
    patient_hn     VARCHAR(64)  NOT NULL,
    first_name_th  VARCHAR(255),
    middle_name_th VARCHAR(255),
    last_name_th   VARCHAR(255),
    first_name_en  VARCHAR(255),
    middle_name_en VARCHAR(255),
    last_name_en   VARCHAR(255),
    date_of_birth  DATE,
    national_id    VARCHAR(32),
    passport_id    VARCHAR(32),
    phone_number   VARCHAR(32),
    email          VARCHAR(255),
    gender         CHAR(1),
    created_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ  NOT NULL DEFAULT now(),
    CONSTRAINT patients_hospital_hn_key UNIQUE (hospital_id, patient_hn),
    CONSTRAINT patients_gender_check CHECK (gender IS NULL OR gender IN ('M', 'F'))
);

-- Partial unique indexes: an identifier is unique inside a hospital when it is
-- present, but many patients legitimately have no passport (or no national id).
CREATE UNIQUE INDEX IF NOT EXISTS patients_hospital_national_id_key
    ON patients (hospital_id, national_id) WHERE national_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS patients_hospital_passport_id_key
    ON patients (hospital_id, passport_id) WHERE passport_id IS NOT NULL;

-- Search support: every lookup is scoped by hospital_id first.
CREATE INDEX IF NOT EXISTS patients_hospital_dob_idx ON patients (hospital_id, date_of_birth);
CREATE INDEX IF NOT EXISTS patients_hospital_phone_idx ON patients (hospital_id, phone_number);
CREATE INDEX IF NOT EXISTS patients_hospital_email_idx ON patients (hospital_id, lower(email));
CREATE INDEX IF NOT EXISTS patients_hospital_first_name_en_idx ON patients (hospital_id, lower(first_name_en));
CREATE INDEX IF NOT EXISTS patients_hospital_last_name_en_idx ON patients (hospital_id, lower(last_name_en));
CREATE INDEX IF NOT EXISTS patients_hospital_first_name_th_idx ON patients (hospital_id, lower(first_name_th));
CREATE INDEX IF NOT EXISTS patients_hospital_last_name_th_idx ON patients (hospital_id, lower(last_name_th));
