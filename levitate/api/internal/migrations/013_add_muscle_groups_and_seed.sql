-- +goose Up

ALTER TABLE muscles ADD COLUMN muscle_group TEXT NOT NULL DEFAULT '';

INSERT INTO muscles (name, muscle_group) VALUES

-- Chest
('Pectoralis Major',         'Chest'),
('Pectoralis Minor',         'Chest'),

-- Back
('Latissimus Dorsi',         'Back'),
('Trapezius',                'Back'),
('Rhomboid Major',           'Back'),
('Rhomboid Minor',           'Back'),
('Erector Spinae',           'Back'),

-- Shoulders
('Deltoid (Anterior)',       'Shoulders'),
('Deltoid (Lateral)',        'Shoulders'),
('Deltoid (Posterior)',      'Shoulders'),

-- Arms
('Biceps Brachii',           'Arms'),
('Brachialis',               'Arms'),
('Brachioradialis',          'Arms'),
('Triceps Brachii',          'Arms'),

-- Forearms
('Flexor Carpi Radialis',    'Forearms'),
('Flexor Carpi Ulnaris',     'Forearms'),
('Extensor Carpi Radialis',  'Forearms'),
('Extensor Carpi Ulnaris',   'Forearms'),

-- Core / Abdomen
('Rectus Abdominis',         'Core / Abdomen'),
('External Oblique',         'Core / Abdomen'),
('Internal Oblique',         'Core / Abdomen'),
('Transversus Abdominis',    'Core / Abdomen'),

-- Hips / Glutes
('Gluteus Maximus',          'Hips / Glutes'),
('Gluteus Medius',           'Hips / Glutes'),
('Gluteus Minimus',          'Hips / Glutes'),
('Iliopsoas',                'Hips / Glutes'),

-- Thighs
('Quadriceps Femoris',       'Thighs'),
('Rectus Femoris',           'Thighs'),
('Vastus Lateralis',         'Thighs'),
('Vastus Medialis',          'Thighs'),
('Vastus Intermedius',       'Thighs'),

-- Hamstrings
('Biceps Femoris',           'Hamstrings'),
('Semitendinosus',           'Hamstrings'),
('Semimembranosus',          'Hamstrings'),

-- Inner / Outer Thigh
('Adductor Longus',          'Inner / Outer Thigh'),
('Adductor Brevis',          'Inner / Outer Thigh'),
('Adductor Magnus',          'Inner / Outer Thigh'),
('Gracilis',                 'Inner / Outer Thigh'),
('Tensor Fasciae Latae',     'Inner / Outer Thigh'),

-- Lower Legs
('Gastrocnemius',            'Lower Legs'),
('Soleus',                   'Lower Legs'),
('Tibialis Anterior',        'Lower Legs')

ON CONFLICT (name) DO UPDATE SET muscle_group = EXCLUDED.muscle_group;

-- +goose Down

DELETE FROM muscles WHERE muscle_group != '';
ALTER TABLE muscles DROP COLUMN muscle_group;
