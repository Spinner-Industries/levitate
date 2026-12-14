-- +goose Up
-- Each muscle's MuscleMap region (the case name of MuscleMap's Muscle enum), so
-- the iOS muscle diagram never has to map anatomy itself. Catalog rule M7.
ALTER TABLE muscles ADD COLUMN IF NOT EXISTS body_region TEXT;

ALTER TABLE muscles DROP CONSTRAINT IF EXISTS muscles_body_region_check;
ALTER TABLE muscles ADD CONSTRAINT muscles_body_region_check CHECK (body_region IN (
  'abs', 'adductors', 'ankles', 'biceps', 'calves', 'chest', 'deltoids', 'feet',
  'forearm', 'frontDeltoid', 'gluteal', 'hamstring', 'hands', 'head', 'hipFlexors',
  'innerQuad', 'knees', 'lowerAbs', 'lowerBack', 'lowerChest', 'lowerTrapezius',
  'neck', 'obliques', 'outerQuad', 'quadriceps', 'rearDeltoid', 'rhomboids',
  'rotatorCuff', 'serratus', 'tibialis', 'trapezius', 'triceps', 'upperAbs',
  'upperBack', 'upperChest', 'upperTrapezius'
));

UPDATE muscles m SET body_region = v.body_region
FROM (VALUES
  ('Biceps Brachii', 'biceps'),
  ('Brachialis', 'biceps'),
  ('Brachioradialis', 'forearm'),
  ('Triceps Brachii', 'triceps'),
  ('Erector Spinae', 'lowerBack'),
  ('Latissimus Dorsi', 'upperBack'),
  ('Multifidus', 'lowerBack'),
  ('Rhomboid Major', 'rhomboids'),
  ('Rhomboid Minor', 'rhomboids'),
  ('Trapezius', 'trapezius'),
  ('Pectoralis Major', 'chest'),
  ('Pectoralis Minor', 'chest'),
  ('External Oblique', 'obliques'),
  ('Internal Oblique', 'obliques'),
  ('Rectus Abdominis', 'abs'),
  ('Transversus Abdominis', 'abs'),
  ('Extensor Carpi Radialis', 'forearm'),
  ('Extensor Carpi Ulnaris', 'forearm'),
  ('Flexor Carpi Radialis', 'forearm'),
  ('Flexor Carpi Ulnaris', 'forearm'),
  ('Biceps Femoris', 'hamstring'),
  ('Semimembranosus', 'hamstring'),
  ('Semitendinosus', 'hamstring'),
  ('Gluteus Maximus', 'gluteal'),
  ('Gluteus Medius', 'gluteal'),
  ('Gluteus Minimus', 'gluteal'),
  ('Iliopsoas', 'hipFlexors'),
  ('Adductor Brevis', 'adductors'),
  ('Adductor Longus', 'adductors'),
  ('Adductor Magnus', 'adductors'),
  ('Gracilis', 'adductors'),
  ('Tensor Fasciae Latae', 'gluteal'),
  ('Fibularis Brevis', 'calves'),
  ('Fibularis Longus', 'calves'),
  ('Gastrocnemius', 'calves'),
  ('Soleus', 'calves'),
  ('Tibialis Anterior', 'tibialis'),
  ('Tibialis Posterior', 'calves'),
  ('Levator Scapulae', 'neck'),
  ('Longus Capitis', 'neck'),
  ('Longus Colli', 'neck'),
  ('Sternocleidomastoid', 'neck'),
  ('Deltoid (Anterior)', 'frontDeltoid'),
  ('Deltoid (Lateral)', 'deltoids'),
  ('Deltoid (Posterior)', 'rearDeltoid'),
  ('Infraspinatus', 'rotatorCuff'),
  ('Serratus Anterior', 'serratus'),
  ('Subscapularis', 'rotatorCuff'),
  ('Supraspinatus', 'rotatorCuff'),
  ('Teres Minor', 'rotatorCuff'),
  ('Quadriceps Femoris', 'quadriceps'),
  ('Rectus Femoris', 'quadriceps'),
  ('Vastus Intermedius', 'quadriceps'),
  ('Vastus Lateralis', 'outerQuad'),
  ('Vastus Medialis', 'innerQuad')
) AS v(name, body_region)
WHERE m.name = v.name AND m.body_region IS DISTINCT FROM v.body_region;

-- The lowercase names migration 012 carried over from muscle_targeted. Production
-- dropped them for the curated list above, but every database built from these
-- migrations still links the seeded catalog to them.
UPDATE muscles m SET body_region = v.body_region
FROM (VALUES
  ('abs', 'abs'),
  ('back', 'upperBack'),
  ('biceps', 'biceps'),
  ('brachialis', 'biceps'),
  ('calves', 'calves'),
  ('chest', 'chest'),
  ('core', 'abs'),
  ('forearms', 'forearm'),
  ('front delts', 'frontDeltoid'),
  ('glutes', 'gluteal'),
  ('grip', 'forearm'),
  ('hamstrings', 'hamstring'),
  ('hip abductors', 'gluteal'),
  ('hip flexors', 'hipFlexors'),
  ('inner thighs', 'adductors'),
  ('lats', 'upperBack'),
  ('lower abs', 'lowerAbs'),
  ('lower back', 'lowerBack'),
  ('lower chest', 'lowerChest'),
  ('obliques', 'obliques'),
  ('outer glutes', 'gluteal'),
  ('quads', 'quadriceps'),
  ('rear delts', 'rearDeltoid'),
  ('rhomboids', 'rhomboids'),
  ('rotator cuff', 'rotatorCuff'),
  ('shoulders', 'deltoids'),
  ('side delts', 'deltoids'),
  ('traps', 'trapezius'),
  ('triceps', 'triceps'),
  ('upper back', 'upperBack'),
  ('upper chest', 'upperChest')
) AS v(name, body_region)
WHERE m.name = v.name AND m.body_region IS NULL;

-- Legacy names that aren't anatomy have no region to draw; dropping them drops
-- their links. Any other muscle without a region is removed only if nothing
-- links to it. A linked one has to be mapped by hand, and SET NOT NULL fails
-- until it is. Both deletes are copied first so the Down can put them back.
CREATE TABLE IF NOT EXISTS muscles_dropped_for_body_region (
  id           UUID PRIMARY KEY,
  name         TEXT NOT NULL,
  muscle_group TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS movement_muscles_dropped_for_body_region (
  movement_id UUID NOT NULL,
  muscle_id   UUID NOT NULL,
  is_primary  BOOLEAN NOT NULL,
  PRIMARY KEY (movement_id, muscle_id)
);
INSERT INTO movement_muscles_dropped_for_body_region (movement_id, muscle_id, is_primary)
SELECT mm.movement_id, mm.muscle_id, mm.is_primary
FROM movement_muscles mm JOIN muscles mu ON mu.id = mm.muscle_id
WHERE mu.body_region IS NULL AND mu.name IN ('legs', 'cardiovascular', 'full body', 'conditioning')
ON CONFLICT DO NOTHING;
INSERT INTO muscles_dropped_for_body_region (id, name, muscle_group)
SELECT mu.id, mu.name, mu.muscle_group FROM muscles mu
WHERE mu.body_region IS NULL
  AND (mu.name IN ('legs', 'cardiovascular', 'full body', 'conditioning')
       OR NOT EXISTS (SELECT 1 FROM movement_muscles mm WHERE mm.muscle_id = mu.id))
ON CONFLICT DO NOTHING;
DELETE FROM muscles
WHERE body_region IS NULL AND name IN ('legs', 'cardiovascular', 'full body', 'conditioning');
DELETE FROM muscles mu
WHERE mu.body_region IS NULL
  AND NOT EXISTS (SELECT 1 FROM movement_muscles mm WHERE mm.muscle_id = mu.id);

ALTER TABLE muscles ALTER COLUMN body_region SET NOT NULL;

-- +goose Down
ALTER TABLE muscles DROP CONSTRAINT IF EXISTS muscles_body_region_check;
ALTER TABLE muscles DROP COLUMN IF EXISTS body_region;
-- Put back the muscles and links the Up deleted. Staging and production ran
-- the Up before it kept a copy, so there the copy tables don't exist and the
-- deleted legacy muscles are gone for good; nothing is restored. A link whose
-- movement has since been deleted is not restored.
-- +goose StatementBegin
DO $$
BEGIN
    IF to_regclass('muscles_dropped_for_body_region') IS NOT NULL THEN
        INSERT INTO muscles (id, name, muscle_group)
        SELECT id, name, muscle_group FROM muscles_dropped_for_body_region
        ON CONFLICT DO NOTHING;
    END IF;
    IF to_regclass('movement_muscles_dropped_for_body_region') IS NOT NULL THEN
        INSERT INTO movement_muscles (movement_id, muscle_id, is_primary)
        SELECT d.movement_id, d.muscle_id, d.is_primary
        FROM movement_muscles_dropped_for_body_region d
        WHERE EXISTS (SELECT 1 FROM movements m WHERE m.id = d.movement_id)
          AND EXISTS (SELECT 1 FROM muscles mu WHERE mu.id = d.muscle_id)
        ON CONFLICT DO NOTHING;
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE IF EXISTS movement_muscles_dropped_for_body_region;
DROP TABLE IF EXISTS muscles_dropped_for_body_region;
