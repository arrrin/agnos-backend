-- The middleware only talks to hospitals it knows about. Seeding them keeps
-- /staff/create usable out of the box without an extra admin API.
INSERT INTO hospitals (code, name_th, name_en)
VALUES
    ('hospital-a', 'โรงพยาบาลเอ', 'Hospital A'),
    ('hospital-b', 'โรงพยาบาลบี', 'Hospital B')
ON CONFLICT (code) DO NOTHING;
