-- The public test set (ADR 069, #3199): a little data, written for testing,
-- for a database built from the public migrations, which carry schema and a
-- few lookups but no catalog, programs, figures or accounts. Loaded by the
-- API tests (testutil), the local stack and `go run ./cmd/load-testset`.
--
-- Everything here is made up. Ids are fixed (7e57…) so loading twice changes
-- nothing, and so a test can tell these rows from its own. A row that cannot
-- go in (a catalog already has an exercise of that name) is skipped, and rows
-- pointing at it get NULL rather than failing. No movement or family carries
-- a figure: the apps must cope without one.

-- ── Users: an admin and two lifters ────────────────────────────────────────
INSERT INTO users (id, apple_id, email) VALUES
    ('7e570000-0000-0000-0001-000000000001', 'testset:admin',  'admin@testset.invalid'),
    ('7e570000-0000-0000-0001-000000000002', 'testset:lifter', 'lifter@testset.invalid'),
    ('7e570000-0000-0000-0001-000000000003', 'testset:friend', 'friend@testset.invalid')
ON CONFLICT DO NOTHING;

INSERT INTO user_profiles (id, name, email, role, handle, display_name, terms_accepted_at, onboarding_completed_at)
SELECT v.id::uuid, v.name, v.email, v.role::user_role, v.handle, v.name, now(), now()
FROM (VALUES
    ('7e570000-0000-0000-0001-000000000001', 'Test Admin',  'admin@testset.invalid',  'admin', 'testset_admin'),
    ('7e570000-0000-0000-0001-000000000002', 'Test Lifter', 'lifter@testset.invalid', 'user',  'testset_lifter'),
    ('7e570000-0000-0000-0001-000000000003', 'Test Friend', 'friend@testset.invalid', 'user',  'testset_friend')
) AS v (id, name, email, role, handle)
JOIN users u ON u.id = v.id::uuid
ON CONFLICT DO NOTHING;

-- ── Movements: six patterns ────────────────────────────────────────────────
INSERT INTO movements (id, name, category, notes, is_custom, catalog_status, pose_status) VALUES
    ('7e570000-0000-0000-0002-000000000001', 'Squat',           'Legs', 'Test movement: bend at hips and knees.',   false, 'approved', 'none'),
    ('7e570000-0000-0000-0002-000000000002', 'Hip Hinge',       'Legs', 'Test movement: bend at the hips.',         false, 'approved', 'none'),
    ('7e570000-0000-0000-0002-000000000003', 'Horizontal Push', 'Push', 'Test movement: push away from the chest.', false, 'approved', 'none'),
    ('7e570000-0000-0000-0002-000000000004', 'Vertical Push',   'Push', 'Test movement: push overhead.',            false, 'approved', 'none'),
    ('7e570000-0000-0000-0002-000000000005', 'Vertical Pull',   'Pull', 'Test movement: pull down from overhead.',  false, 'approved', 'none'),
    ('7e570000-0000-0000-0002-000000000006', 'Horizontal Pull', 'Pull', 'Test movement: pull toward the chest.',    false, 'approved', 'none')
ON CONFLICT DO NOTHING;

-- Muscles are a public lookup, so links go by name.
INSERT INTO movement_muscles (movement_id, muscle_id, is_primary)
SELECT mv.id, m.id, v.is_primary
FROM (VALUES
    ('7e570000-0000-0000-0002-000000000001', 'Quadriceps Femoris', true),
    ('7e570000-0000-0000-0002-000000000001', 'Gluteus Maximus',    false),
    ('7e570000-0000-0000-0002-000000000002', 'Biceps Femoris',     true),
    ('7e570000-0000-0000-0002-000000000002', 'Erector Spinae',     false),
    ('7e570000-0000-0000-0002-000000000003', 'Pectoralis Major',   true),
    ('7e570000-0000-0000-0002-000000000003', 'Triceps Brachii',    false),
    ('7e570000-0000-0000-0002-000000000004', 'Deltoid (Anterior)', true),
    ('7e570000-0000-0000-0002-000000000005', 'Latissimus Dorsi',   true),
    ('7e570000-0000-0000-0002-000000000005', 'Biceps Brachii',     false),
    ('7e570000-0000-0000-0002-000000000006', 'Rhomboid Major',     true)
) AS v (movement_id, muscle, is_primary)
JOIN movements mv ON mv.id = v.movement_id::uuid
JOIN muscles m ON m.name = v.muscle
ON CONFLICT DO NOTHING;

-- ── Exercises: nine, each its own family ──────────────────────────────────
INSERT INTO exercise_families (id, name, movement_id, is_custom, catalog_status, pose_status)
SELECT v.id::uuid, v.name, (SELECT id FROM movements WHERE id = v.movement_id::uuid), false, 'approved', 'none'
FROM (VALUES
    ('7e570000-0000-0000-0003-000000000001', 'Back Squat',        '7e570000-0000-0000-0002-000000000001'),
    ('7e570000-0000-0000-0003-000000000002', 'Goblet Squat',      '7e570000-0000-0000-0002-000000000001'),
    ('7e570000-0000-0000-0003-000000000003', 'Romanian Deadlift', '7e570000-0000-0000-0002-000000000002'),
    ('7e570000-0000-0000-0003-000000000004', 'Bench Press',       '7e570000-0000-0000-0002-000000000003'),
    ('7e570000-0000-0000-0003-000000000005', 'Push-Up',           '7e570000-0000-0000-0002-000000000003'),
    ('7e570000-0000-0000-0003-000000000006', 'Overhead Press',    '7e570000-0000-0000-0002-000000000004'),
    ('7e570000-0000-0000-0003-000000000007', 'Lat Pulldown',      '7e570000-0000-0000-0002-000000000005'),
    ('7e570000-0000-0000-0003-000000000008', 'Seated Row',        '7e570000-0000-0000-0002-000000000006'),
    ('7e570000-0000-0000-0003-000000000009', 'Deadlift',          '7e570000-0000-0000-0002-000000000002')
) AS v (id, name, movement_id)
ON CONFLICT DO NOTHING;

INSERT INTO exercises (id, name, movement_id, movement_name, family_id, exercise_type, suggested_sets, suggested_reps, resistance_type, weight_type, is_custom, catalog_status)
SELECT v.id::uuid, v.name,
       (SELECT id FROM movements WHERE id = v.movement_id::uuid), v.movement_name,
       (SELECT id FROM exercise_families WHERE id = v.family_id::uuid),
       'set', v.sets, v.reps, v.resistance_type, v.weight_type, false, 'approved'
FROM (VALUES
    ('7e570000-0000-0000-0004-000000000001', 'Back Squat',        '7e570000-0000-0000-0002-000000000001', 'Squat',           '7e570000-0000-0000-0003-000000000001', 3, 5,  'weight',     'total'),
    ('7e570000-0000-0000-0004-000000000002', 'Goblet Squat',      '7e570000-0000-0000-0002-000000000001', 'Squat',           '7e570000-0000-0000-0003-000000000002', 3, 10, 'weight',     'total'),
    ('7e570000-0000-0000-0004-000000000003', 'Romanian Deadlift', '7e570000-0000-0000-0002-000000000002', 'Hip Hinge',       '7e570000-0000-0000-0003-000000000003', 3, 8,  'weight',     'total'),
    ('7e570000-0000-0000-0004-000000000004', 'Bench Press',       '7e570000-0000-0000-0002-000000000003', 'Horizontal Push', '7e570000-0000-0000-0003-000000000004', 3, 5,  'weight',     'total'),
    ('7e570000-0000-0000-0004-000000000005', 'Push-Up',           '7e570000-0000-0000-0002-000000000003', 'Horizontal Push', '7e570000-0000-0000-0003-000000000005', 3, 12, 'bodyweight', NULL),
    ('7e570000-0000-0000-0004-000000000006', 'Overhead Press',    '7e570000-0000-0000-0002-000000000004', 'Vertical Push',   '7e570000-0000-0000-0003-000000000006', 3, 6,  'weight',     'total'),
    ('7e570000-0000-0000-0004-000000000007', 'Lat Pulldown',      '7e570000-0000-0000-0002-000000000005', 'Vertical Pull',   '7e570000-0000-0000-0003-000000000007', 3, 10, 'machine',    NULL),
    ('7e570000-0000-0000-0004-000000000008', 'Seated Row',        '7e570000-0000-0000-0002-000000000006', 'Horizontal Pull', '7e570000-0000-0000-0003-000000000008', 3, 10, 'machine',    NULL),
    ('7e570000-0000-0000-0004-000000000009', 'Deadlift',          '7e570000-0000-0000-0002-000000000002', 'Hip Hinge',       '7e570000-0000-0000-0003-000000000009', 3, 5,  'weight',     'total')
) AS v (id, name, movement_id, movement_name, family_id, sets, reps, resistance_type, weight_type)
ON CONFLICT DO NOTHING;

-- ── Workouts: two marketplace sessions ─────────────────────────────────────
INSERT INTO workouts (id, root_id, version, name, workout_type, notes, created_by, catalog_status, edit_permission) VALUES
    ('7e570000-0000-0000-0005-000000000001', '7e570000-0000-0000-0005-000000000001', 1, 'Test Full Body A', 'professional', 'Test workout: squat, push, pull.', NULL, 'approved', 'full'),
    ('7e570000-0000-0000-0005-000000000002', '7e570000-0000-0000-0005-000000000002', 1, 'Test Full Body B', 'professional', 'Test workout: hinge, press, row.', NULL, 'approved', 'full')
ON CONFLICT DO NOTHING;

INSERT INTO workout_sections (id, workout_id, name, sort_order) VALUES
    ('7e570000-0000-0000-0006-000000000001', '7e570000-0000-0000-0005-000000000001', 'Warmup', 0),
    ('7e570000-0000-0000-0006-000000000002', '7e570000-0000-0000-0005-000000000001', 'Main',   1),
    ('7e570000-0000-0000-0006-000000000003', '7e570000-0000-0000-0005-000000000002', 'Warmup', 0),
    ('7e570000-0000-0000-0006-000000000004', '7e570000-0000-0000-0005-000000000002', 'Main',   1)
ON CONFLICT DO NOTHING;

INSERT INTO workout_exercises (id, workout_id, section_id, section, sort_order, movement_id, movement_name, exercise_name, family_id, default_exercise_id, exercise_type, suggested_sets, suggested_reps, resistance_type, weight_type, rest_duration)
SELECT v.id::uuid, v.workout_id::uuid, v.section_id::uuid, v.section, v.sort_order,
       (SELECT id FROM movements WHERE id = v.movement_id::uuid), v.movement_name, v.exercise_name,
       (SELECT id FROM exercise_families WHERE id = v.family_id::uuid),
       (SELECT id FROM exercises WHERE id = v.exercise_id::uuid),
       'set', v.sets, v.reps, v.resistance_type, v.weight_type, v.rest
FROM (VALUES
    ('7e570000-0000-0000-0007-000000000001', '7e570000-0000-0000-0005-000000000001', '7e570000-0000-0000-0006-000000000001', 'warmup', 0, '7e570000-0000-0000-0002-000000000003', 'Horizontal Push', 'Push-Up',           '7e570000-0000-0000-0003-000000000005', '7e570000-0000-0000-0004-000000000005', 2, 10, 'bodyweight', NULL,    60),
    ('7e570000-0000-0000-0007-000000000002', '7e570000-0000-0000-0005-000000000001', '7e570000-0000-0000-0006-000000000002', 'main',   0, '7e570000-0000-0000-0002-000000000001', 'Squat',           'Back Squat',        '7e570000-0000-0000-0003-000000000001', '7e570000-0000-0000-0004-000000000001', 3, 5,  'weight',     'total', 120),
    ('7e570000-0000-0000-0007-000000000003', '7e570000-0000-0000-0005-000000000001', '7e570000-0000-0000-0006-000000000002', 'main',   1, '7e570000-0000-0000-0002-000000000003', 'Horizontal Push', 'Bench Press',       '7e570000-0000-0000-0003-000000000004', '7e570000-0000-0000-0004-000000000004', 3, 5,  'weight',     'total', 120),
    ('7e570000-0000-0000-0007-000000000004', '7e570000-0000-0000-0005-000000000001', '7e570000-0000-0000-0006-000000000002', 'main',   2, '7e570000-0000-0000-0002-000000000005', 'Vertical Pull',   'Lat Pulldown',      '7e570000-0000-0000-0003-000000000007', '7e570000-0000-0000-0004-000000000007', 3, 10, 'machine',    NULL,    90),
    ('7e570000-0000-0000-0007-000000000005', '7e570000-0000-0000-0005-000000000002', '7e570000-0000-0000-0006-000000000003', 'warmup', 0, '7e570000-0000-0000-0002-000000000001', 'Squat',           'Goblet Squat',      '7e570000-0000-0000-0003-000000000002', '7e570000-0000-0000-0004-000000000002', 2, 10, 'weight',     'total', 60),
    ('7e570000-0000-0000-0007-000000000006', '7e570000-0000-0000-0005-000000000002', '7e570000-0000-0000-0006-000000000004', 'main',   0, '7e570000-0000-0000-0002-000000000002', 'Hip Hinge',       'Romanian Deadlift', '7e570000-0000-0000-0003-000000000003', '7e570000-0000-0000-0004-000000000003', 3, 8,  'weight',     'total', 120),
    ('7e570000-0000-0000-0007-000000000007', '7e570000-0000-0000-0005-000000000002', '7e570000-0000-0000-0006-000000000004', 'main',   1, '7e570000-0000-0000-0002-000000000004', 'Vertical Push',   'Overhead Press',    '7e570000-0000-0000-0003-000000000006', '7e570000-0000-0000-0004-000000000006', 3, 6,  'weight',     'total', 120),
    ('7e570000-0000-0000-0007-000000000008', '7e570000-0000-0000-0005-000000000002', '7e570000-0000-0000-0006-000000000004', 'main',   2, '7e570000-0000-0000-0002-000000000006', 'Horizontal Pull', 'Seated Row',        '7e570000-0000-0000-0003-000000000008', '7e570000-0000-0000-0004-000000000008', 3, 10, 'machine',    NULL,    90)
) AS v (id, workout_id, section_id, section, sort_order, movement_id, movement_name, exercise_name, family_id, exercise_id, sets, reps, resistance_type, weight_type, rest)
ON CONFLICT DO NOTHING;

-- ── Program: one marketplace progression alternating the two ───────────────
INSERT INTO progressions (id, root_id, version, name, description, goal, category, difficulty, total_weeks, workouts_per_week, source, structure, is_marketplace, created_by) VALUES
    ('7e570000-0000-0000-0008-000000000001', '7e570000-0000-0000-0008-000000000001', 1,
     'Test Two-Week Starter', 'Test program: two weeks of A and B.', 'Strength', 'full body', 'Beginner', 2, 2,
     'catalog',
     '{"week1":[{"workoutRootId":"7e570000-0000-0000-0005-000000000001","name":"Test Full Body A"},{"workoutRootId":"7e570000-0000-0000-0005-000000000002","name":"Test Full Body B"}],"week2":[{"workoutRootId":"7e570000-0000-0000-0005-000000000001","name":"Test Full Body A"},{"workoutRootId":"7e570000-0000-0000-0005-000000000002","name":"Test Full Body B"}]}',
     true, NULL)
ON CONFLICT DO NOTHING;
