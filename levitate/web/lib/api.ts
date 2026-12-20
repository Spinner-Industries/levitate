// API client for the Levitate Go backend.
//
// In the browser all requests go to /api/* which Next.js rewrites to
// ${API_BASE_URL}/levitate/v1/*  (see next.config.ts).
//
// In server components / Route Handlers use the full URL so the request
// never round-trips through the Next.js dev server.

import { purgeBlockedMessage } from "@/lib/archive-purge.mjs";
import { variantConflictId } from "@/lib/family-slot.mjs";
import { aliasConflict } from "@/lib/exercise-aliases.mjs";
import { draftResult, studyActionError } from "@/lib/science.mjs";

const SERVER_BASE =
  (process.env.API_BASE_URL ?? "http://localhost:8080") + "/levitate/v1";

// Relative prefix used from the browser (proxied by Next.js rewrites).
const CLIENT_BASE = "/api";

function base(serverSide: boolean): string {
  return serverSide ? SERVER_BASE : CLIENT_BASE;
}

// ---------------------------------------------------------------------------
// Shared types (mirrors the Go JSON responses — snake_case matches Go tags)
// ---------------------------------------------------------------------------

/** Mirrors handlers.AppConfig: GET /app-config, public. */
export type AppConfig = {
  min_supported_version: string;
  latest_version: string;
  app_store_url: string;
};

/** Mirrors db.PublicPost: GET /posts/{id}/public, unauthenticated. */
export type PublicPost = {
  id: string;
  handle: string | null;
  display_name: string | null;
  workout_name: string;
  date: string;
  duration_seconds: number;
  volume_lb: number;
  volume_kg: number;
  /** Display names of the others who trained in the same together session. */
  trained_with?: string[];
};

/** A pose's load: barbell and single frames place "load", dumbbells "rload" and "lload". */
export type PoseLoad = "none" | "barbell" | "dumbbells" | "single";

/**
 * Mirrors db.Pose: two frames of joint → [x, y, z] on a 160 box,
 * drawn at a yaw. The API serves this shape because every request sends
 * X-Pose-Version: 2.
 */
export type GoPose = {
  v: 2;
  frames: Record<string, [number, number, number]>[];
  load: PoseLoad;
  trace: string[];
  /** A bench or platform: 2–4 [x, y] points, the same in both frames, extruded across z. */
  bench?: [number, number][];
  /** The default view in whole degrees: 0 the side, 90 the front. */
  yaw: number;
};

/** The original side-view pose: the pattern icons, and what the editor edits until it is 3D. */
export type GoPoseV1 = {
  v: 1;
  frames: Record<string, [number, number]>[];
  load: boolean;
  trace: string[];
  bench?: [number, number][];
};

/** Asks the API for v2 poses; without it every pose is its v1 projection. */
export const POSE_VERSION_HEADER = { "X-Pose-Version": "2" };

/** Mirrors db.PoseEntry: a movement or family in the pose editor and queue. */
export type AdminPoseEntry = {
  kind: "movement" | "family";
  id: string;
  name: string;
  movement_id: string | null;
  movement_name: string | null;
  pose: GoPose | null;
  pose_status: "generated" | "reviewed" | "none";
  inherits: boolean;
  resolved_pose: GoPose | null;
  generated_pose: GoPose | null;
  /** A family's movement's pose, to judge whether it fits; null on a movement. */
  movement_pose: GoPose | null;
};

/** A request built by lib/pose-editor.mjs. */
export type PoseRequest = { url: string; method: "PUT" | "DELETE"; body?: unknown };

/** A workout exercise may pin a side; an exercise definition is either of the first two. */
export type Laterality = "bilateral" | "unilateral" | "left" | "right";
export type ExerciseLaterality = "bilateral" | "unilateral";

/** Mirrors db.Exercise JSON from Go. */
export type GoExercise = {
  id: string;
  name: string;
  movement_id: string | null;
  movement_name: string;
  exercise_type: string;
  /** Derived from laterality; read-only. */
  is_bilateral: boolean;
  laterality: ExerciseLaterality;
  catalog_status: string;
  created_at: string;
  updated_at?: string;
  suggested_sets: number | null;
  suggested_reps: number | null;
  resistance_type: string | null;
  weight_type: string | null;
  band_type_id: string | null;
  band_type_name: string | null;
  machine_type_id: string | null;
  machine_type_name: string | null;
  equipment_id: string | null;
  equipment_name: string | null;
  suggested_duration: number | null;
  suggested_distance: number | null;
  distance_unit: string | null;
  notes: string | null;
  is_custom: boolean;
  catalog_note: string | null;
  created_by: string | null;
  movement_notes: string | null;
  movement_category: string | null;
  /** The family this row is one equipment version of. */
  family_id?: string | null;
  family_name?: string | null;
  /** The family's other names, sorted. */
  aliases?: string[];
};

/** Mirrors db.ExerciseFamily JSON: an exercise and its visible equipment versions. */
export type GoExerciseFamily = {
  id: string;
  name: string;
  movement_id: string | null;
  movement_name: string | null;
  is_custom: boolean;
  catalog_status: string;
  /** Other names for the exercise, sorted. */
  aliases?: string[];
  versions: GoExerciseFamilyVersion[];
};

export type GoExerciseFamilyVersion = {
  exercise_id: string;
  name: string;
  equipment_type: string;
  resistance_type: string | null;
  weight_type: string | null;
  is_custom: boolean;
  catalog_status: string;
};

/** POST /exercises/{id}/variants body: only the equipment. */
export type ExerciseVariantBody = {
  resistance_type: string;
  weight_type: string | null;
  band_type_id: string | null;
  machine_type_id: string | null;
  equipment_id: string | null;
};

/** Saved aliases, or the exercise that already has one of the names (409). */
export type FamilyAliasesResult =
  | { status: "saved"; family: GoExerciseFamily }
  | { status: "conflict"; familyId: string; name: string };

/** A new equipment version, or the existing one the family already has (409). */
export type ExerciseVariantResult =
  | { status: "created"; exercise: GoExercise }
  | { status: "exists"; exerciseId: string | null };

export type AdminExerciseUpdate = {
  name: string;
  movement_id: string | null;
  movement_name: string;
  exercise_type: string;
  suggested_sets: number | null;
  suggested_reps: number | null;
  resistance_type: string | null;
  weight_type: string | null;
  band_type_id: string | null;
  machine_type_id: string | null;
  equipment_id: string | null;
  laterality: ExerciseLaterality;
  suggested_duration: number | null;
  suggested_distance: number | null;
  distance_unit: string | null;
  notes: string | null;
  catalog_status: string;
  expected_updated_at?: string | null;
};

export type GoBandType = {
  id: string; company: string; color: string; resistance_level: string; catalog_status: string;
  swatch_hex?: string | null; is_custom?: boolean; catalog_note?: string | null; created_by?: string | null; created_at?: string; updated_at?: string;
};
export type GoMachineType = {
  id: string; name: string; brand: string | null; catalog_status: string;
  base_weight_kg?: number | null; image_url?: string | null; notes?: string | null; machine_category?: string | null;
  /** Manufacturer product page (admin-set). A link out, not media. */
  product_url?: string | null;
  weight_stack_kg?: number | null; min_weight_kg?: number | null; max_weight_kg?: number | null; weight_increment_kg?: number | null;
  is_custom?: boolean; catalog_note?: string | null; created_by?: string | null; created_at?: string; updated_at?: string;
};
export type BandTypeInput = { company: string; color: string; resistance_level: string; swatch_hex: string | null };
export type MachineTypeInput = {
  name: string; brand: string | null; base_weight_kg: number | null; image_url: string | null; notes: string | null; machine_category: string | null;
  weight_stack_kg: number | null; min_weight_kg: number | null; max_weight_kg: number | null; weight_increment_kg: number | null;
  /** "" clears the link; omit to keep it. */
  product_url: string;
};
export type GoGym = {
	id: string; name: string; address: string | null; city: string | null; region: string | null; country: string | null;
	latitude: number | null; longitude: number | null; website: string | null; catalog_status: string; catalog_note?: string | null;
	created_by?: string | null; created_at?: string; updated_at?: string; member_count: number; workout_log_count: number; creator_name?: string;
};
export type GymInput = { name: string; address: string | null; city: string | null; region: string | null; country: string | null; latitude: number | null; longitude: number | null; website: string | null };

/** Admin-curated lookup tables served by /admin/reference-lists/{list}. */
export type ReferenceListKey = "equipment" | "muscles" | "sports" | "resistance-types" | "weight-types";
/** Mirrors db.ReferenceItem; label / sort_order / is_active / body_region are absent for tables without them. */
export type ReferenceItem = { id: string; name: string; label?: string; sort_order?: number; is_active?: boolean; body_region?: string; usage_count: number };
export type ReferenceItemInput = { name: string; label?: string; sort_order?: number; is_active?: boolean; body_region?: string };
export type GoEquipment = { id: string; name: string; sort_order: number; is_active: boolean };
export type GymInventoryItem = {
	id: string; gym_id: string; gym_name: string; kind: "machine_type" | "band_type" | "equipment";
	item_id: string; name: string; status: "pending" | "approved" | "rejected";
	submitted_by?: string | null; submitted_by_name?: string | null; reviewed_by?: string | null;
};
export type GymInventory = { machine_types: GymInventoryItem[]; band_types: GymInventoryItem[]; equipment: GymInventoryItem[] };
export type GymInventoryInput = { machine_types: string[]; band_types: string[]; equipment: string[] };

/** Query params for GET /admin/exercises. */
export type AdminExerciseParams = {
  catalog_status?: string;
  source?: string;
  created_after?: string;
  limit?: number;
  offset?: number;
	deleted?: "only";
};

/** Query params for GET /admin/movements. */
export type AdminMovementParams = {
  catalog_status?: string;
  source?: string;
  created_after?: string;
  q?: string;
	deleted?: "only";
};

export type AdminWorkoutParams = {
  catalog_status?: string;
  source?: string;
  created_after?: string;
  limit?: number;
  offset?: number;
	deleted?: "only";
};

export type CatalogDeleteEntity = "exercises" | "movements" | "workouts";
export type BulkDeletePreviewMap = Record<string, Record<string, unknown>>;
export type BulkDeleteResult = {
  deleted: string[];
  failures: Record<string, { error: string; preview?: Record<string, unknown>; reason?: string }>;
};

export type CatalogSuggestion = {
	id: string;
	entity_type: "movement" | "exercise" | "workout" | "family";
	operation: "add" | "modify" | "delete" | "merge" | "approve" | "advise";
	entity_id: string | null;
	related_entity_id: string | null;
	payload: Record<string, unknown> | null;
	summary: string | null;
	rationale: string;
	confidence: "mechanical" | "judgment";
	status: "pending" | "approved" | "rejected";
	created_by: string | null;
	created_at: string;
	reviewed_by: string | null;
	reviewed_at: string | null;
	review_note: string | null;
};

/** Mirrors db.ArchiveRow — one archived catalog row awaiting purge. */
export type ArchiveRow = {
  id: string;
  entity_id: string;
  name: string;
  detail: string;
  catalog_status: string;
  deleted_at: string;
  deleted_by: string;
  deletion_operation_id: string;
};

/** Mirrors db.AdminUser — one row of GET /admin/users. */
export type AdminUser = {
  id: string;
  name: string;
  email: string;
  role: "user" | "admin";
  sign_in_method: "apple" | "password";
  created_at: string;
  terms_accepted_at: string | null;
  suspended_at: string | null;
  suspension_reason: string | null;
  effective_entitlements: AdminEntitlement[];
};

/** Mirrors db.AdminUserAction — one admin_user_actions audit row. */
export type AdminUserAction = {
  id: string;
  actor_id: string | null;
  actor_email: string | null;
  action: "role_change" | "suspend" | "unsuspend" | "name_change" | "delete" | "entitlement";
  details: Record<string, unknown>;
  created_at: string;
};

/** Mirrors db.Entitlement — one user_entitlements row, or an effective tier. */
export type AdminEntitlement = {
  id: string;
  user_id: string;
  axis: "features" | "ai" | "coaching";
  tier: string;
  expires_at: string | null;
  source: string;
  created_at: string;
  updated_at: string;
};

export type AdminEntitlementGrant = { axis: AdminEntitlement["axis"]; tier: string; expires_at?: string };

export type AdminUserDetail = AdminUser & {
  actions: AdminUserAction[];
  is_self: boolean;
  entitlement_rows: AdminEntitlement[];
};

export type AdminUserUpdate = {
  name?: string;
  role?: AdminUser["role"];
  suspended?: boolean;
  suspension_reason?: string;
};

/** One diagnostics log entry an in-app bug report carries. */
export type BugReportLogEntry = {
  at: string;
  kind: "screen" | "request" | "decode" | "sync" | "audio";
  screen?: string;
  method?: string;
  path?: string;
  status?: number;
  request_id?: string;
  duration_ms?: number;
  error?: string;
  operation?: string;
};

export type ExerciseFlagCategory = "wrong_video" | "wrong_muscles" | "wrong_name" | "wrong_equipment" | "duplicate" | "other";

/** Mirrors db.CatalogFlagDetail for an exercise flag. `item_name` is the raw exercise name. */
export type ExerciseFlag = {
  id: string;
  item_type: "exercise";
  item_id: string;
  flagged_by: string;
  category: ExerciseFlagCategory;
  reason: string;
  status: "open" | "resolved";
  created_at: string;
  updated_at: string;
  item_name: string;
  movement_name?: string;
  resistance_type?: string;
  weight_type?: string;
  open_flag_count?: number;
};

/** "edit" marks the flags fixed; "none" dismisses them. */
export type ExerciseFlagAction = "edit" | "none";

export type BugReportStatus = "new" | "triaged" | "duplicate" | "dismissed";

export type BugReportKind = "bug" | "idea";

/** Mirrors db.BugReport. `log` is only on the detail response. */
export type BugReport = {
  id: string;
  user_id: string;
  kind: BugReportKind;
  description: string;
  expected: string | null;
  app_version: string;
  build: string;
  os_version: string;
  device_model: string;
  environment: string;
  screen: string;
  log?: BugReportLogEntry[];
  has_screenshot: boolean;
  status: BugReportStatus;
  github_issue: number | null;
  triage_note: string;
  created_at: string;
  triaged_at: string | null;
};

export type BugReportTriage = {
  status: BugReportStatus;
  triage_note: string;
  github_issue: number | null;
};

/** What DELETE /admin/users/{id} would remove, keyed by table. */
export type AdminUserDeletePreview = {
  counts: Record<string, number>;
  apple_revocation: "will_revoke" | "no_credential" | "not_apple" | "sends_off";
};

export type GoSport = {
  id: string;
  name: string;
  label: string;
  sort_order: number;
  is_active: boolean;
};

/** Mirrors db.Workout JSON from Go. */
// ── Admin: progressions ──────────────────────────────────────────────────

export type AdminProgression = {
  id: string;
  root_id: string;
  version: number;
  name: string;
  description: string | null;
  goal: string | null;
  category: string;
  difficulty: string;
  total_weeks: number;
  workouts_per_week: number;
  source: string;
  structure: string;
  icon: string | null;
  is_marketplace: boolean;
  created_by: string | null;
  created_at: string;
  updated_at: string;
  creator_name: string | null;
  enrollment_count: number;
  active_enrollment_count: number;
  workout_ref_count: number;
  missing_workout_count: number;
};

export type AdminProgressionWorkout = {
  root_id: string;
  workout_id: string | null;
  name: string | null;
  catalog_status: string | null;
  exercise_count: number;
  state: "live" | "deleted" | "missing";
  structure_name: string;
};

export type AdminProgressionDetail = AdminProgression & {
  weeks: { week: number; workouts: AdminProgressionWorkout[] }[];
  structure_error: string | null;
};

export type GoWorkout = {
  id: string;
  name: string;
  workout_type: string;
  default_session_mode: string;
  default_rest_duration: number;
  setup_duration: number;
  exercise_count: number;
  catalog_status: string;
  catalog_note: string | null;
  sport_name: string | null;
  sport_id: string | null;
  created_by: string | null;
  root_id: string;
  version: number;
  edit_permission: string;
  notes: string | null;
  created_at: string;
  updated_at: string;
  /** When the workout was archived; null or absent when it is not. */
  archived_at?: string | null;
};

/** Per-set ramp row for a workout exercise. */
export type GoWorkoutExerciseSet = {
  id: string;
  workout_exercise_id: string;
  set_index: number;
  set_type: string;
  reps_lo: number | null;
  reps_hi: number | null;
  duration_sec: number | null;
  tempo: string | null;
  target_rpe_lo: number | null;
  target_rpe_hi: number | null;
  target_weight?: number | null;
  /** "lb" when null. */
  target_weight_unit?: string | null;
  weight_hint: string | null;
  rest_after_sec: number | null;
  notes: string | null;
  /** A movement slot set's target weight per equipment type. */
  loads?: GoWorkoutExerciseSetLoad[];
};

export type GoWorkoutExerciseSetLoad = {
  equipment_type: string;
  target_weight: number;
  target_weight_unit: string;
};

/** An exercise a movement slot offers, or one it hides. */
export type GoSlotExercise = {
  exercise_id: string;
  name: string;
  equipment_type?: string;
};

/** One exercise slot in a workout. */
export type GoWorkoutExercise = {
  id: string;
  workout_id: string;
  movement_id: string | null;
  movement_name: string;
  exercise_name: string;
  exercise_type: string;
  section: string;
  section_id: string | null;
  sort_order: number;
  suggested_sets: number | null;
  suggested_reps: number | null;
  suggested_duration: number | null;
  suggested_distance: number | null;
  distance_unit: string | null;
  resistance_type: string | null;
  weight_type: string | null;
  /** Derived from laterality; read-only. */
  is_bilateral: boolean;
  laterality: Laterality;
  notes: string | null;
  superset_id: string | null;
  is_optional: boolean;
  catalog_exercise_id: string | null;
  sets: GoWorkoutExerciseSet[];
  /** "movement" for "Any <movement>": the trainee picks the exercise.
   * "family" for "<Exercise> — any equipment": the trainee picks the equipment.
   * "body_area" for "Any <muscle groups>": the trainee picks a movement and exercise. */
  slot_kind?: "exercise" | "movement" | "family" | "body_area";
  family_id?: string | null;
  /** A body-area slot's muscle groups, e.g. ["Hamstrings", "Hips / Glutes"]. */
  muscle_groups?: string[] | null;
  default_exercise_id?: string | null;
  default_exercise_name?: string | null;
  excluded_exercise_ids?: string[];
  excluded_exercises?: GoSlotExercise[];
  options?: GoSlotExercise[];
  interval?: { work_duration_sec: number; rest_duration_sec: number; rounds: number } | null;
  cardio?: { modality: string } | null;
};

/** Superset group inside a workout. */
export type GoSuperset = {
  id: string;
  workout_id: string;
  name: string;
  section: string;
  section_id: string | null;
  sort_order: number;
  rounds: number;
  group_kind: "superset" | "choice";
  is_optional: boolean;
  rest_between_exercises_sec: number;
  rest_after_round_sec: number;
  setup_sec: number;
  side_order: "per_exercise" | "per_side";
};

export type GoWorkoutSection = {
  id: string;
  name: string;
  sort_order: number;
  is_optional: boolean;
  /** How the section runs in a session; null is the athlete's choice. */
  session_mode: "youLead" | "appLeads" | null;
};

/** Full workout with exercises and supersets (admin GET response). */
export type GoWorkoutDetail = GoWorkout & {
  sections: GoWorkoutSection[];
  exercises: GoWorkoutExercise[];
  supersets: GoSuperset[];
};

/** Response from GET /admin/catalog-submissions. */
export type CatalogSubmissions = {
  movements: GoMovement[];
  band_types: GoBandType[] | null;
  machine_types: GoMachineType[] | null;
	gyms: GoGym[] | null;
	gym_inventory: number;
};

/** Mirrors db.Movement JSON from Go. */
export type GoMovement = {
  id: string;
  name: string;
  category: string;
  muscle_targeted: string[];
  muscle_links: Array<{ name: string; is_primary: boolean; body_region: string }>;
  icon: string;
  video_url?: string | null;
  notes?: string | null;
  is_custom: boolean;
  catalog_status: string;
  catalog_note?: string | null;
  created_by?: string | null;
  has_photo: boolean;
  slug?: string | null;
  /** JSON array of step strings, or null. */
  instructions?: string[] | null;
  /** JSON array of muscle name strings, or null. */
  secondary_muscles?: string[] | null;
  common_mistakes?: string | null;
  cues?: string | null;
  current_revision_id?: string | null;
  created_at: string;
  /** The movement's figure; null when it has none. */
  pose?: GoPose | null;
  pose_source?: "movement" | null;
};

/** Mirrors db.MovementRelationEnriched JSON from Go. */
export type GoMovementRelationEnriched = {
  id: string;
  parent_movement_id: string;
  parent_movement_name: string;
  parent_movement_slug?: string | null;
  child_movement_id: string;
  child_movement_name: string;
  child_movement_slug?: string | null;
  type: "variation" | "regression" | "progression";
  created_by: string;
  created_at: string;
};

/** @deprecated Use MovementSource directly. */
export type GoMovementSource = MovementSource;

/** Mirrors db.Muscle JSON from Go. */
export type GoMuscle = {
  id: string;
  name: string;
  muscle_group: string;
  body_region: string;
};

/** Paginated response from GET /movements/catalog. */
export type MovementCatalogPage = {
  movements: GoMovement[];
  total: number;
  page: number;
  limit: number;
  categories: string[];
};

/** Query params for the public catalog endpoint. */
export type MovementCatalogParams = {
  q?: string;
  category?: string;
  muscle?: string;
  page?: number;
  limit?: number;
};

/** Composite response returned by GET /movements/{slug}. */
export type MovementPageResponse = {
  movement: GoMovement;
  sources: GoMovementSource[];
  relations: GoMovementRelationEnriched[];
  voteScore: number;
};

export type MovementRevision = {
  id: string;
  movement_id: string;
  version: number;
  description?: string;
  instructions?: string[];
  common_mistakes?: string;
  cues?: string;
  change_summary: string;
  created_by: string;
  created_at: string;
  status: "pending" | "approved" | "rejected";
  review_note?: string;
};

// Mirrors db.MovementSource — Go uses snake_case JSON tags.
export type MovementSource = {
  id: string;
  movement_id: string;
  type: string;
  title: string;
  author: string | null;
  url: string | null;
  publisher: string | null;
  published_at: string | null;
  is_verified: boolean;
  added_by: string;
  created_at: string;
};

/** Enriched pending revision row returned by GET /admin/revisions. */
export type PendingRevisionDetail = {
  // Revision
  id: string;
  movement_id: string;
  version: number;
  description?: string | null;
  instructions?: string[] | null;
  common_mistakes?: string | null;
  cues?: string | null;
  change_summary?: string | null;
  created_by?: string | null;
  created_at: string;
  status: string;
  // Movement info
  movement_name: string;
  movement_slug?: string | null;
  // Current movement values (for side-by-side diff)
  current_notes?: string | null;
  current_instructions?: string[] | null;
  current_common_mistakes?: string | null;
  current_cues?: string | null;
  // Submitter
  submitter_name?: string | null;
  // Pending only: the fields approving writes, and the fields it changed that
  // were changed on the movement since it was submitted (Approve refuses those).
  changed_fields?: string[] | null;
  conflict_fields?: string[] | null;
};

/** Approved revision enriched with submitter name, returned by public history endpoints. */
export type ApprovedRevision = {
  id: string;
  movement_id: string;
  version: number;
  description?: string | null;
  instructions?: string[] | null;
  common_mistakes?: string | null;
  cues?: string | null;
  change_summary?: string | null;
  created_at: string;
  approved_at: string;
  submitter_name?: string | null;
};

// GET /contributors/{id}/reputation sends camelCase keys (db.ContributorReputation).
export type ContributorReputation = {
  userId: string;
  score: number;
  acceptedEdits: number;
  rejectedEdits: number;
  flagsReceived: number;
};

/** db.UserProfile.role: who may use the admin routes. */
export type UserProfileRole = "user" | "admin";

export type ContributorRevision = {
  id: string;
  movement_id: string;
  version: number;
  change_summary: string | null;
  created_at: string;
  status: "approved";
  movement_name: string;
  movement_slug: string | null;
};


// ---------------------------------------------------------------------------
// Science library
// ---------------------------------------------------------------------------

export type StudyStatus = "draft" | "published" | "archived";

/** Where a study is in the draft queue; null when nothing is pending. */
export type StudyDraftState = "queued" | "drafting" | "failed" | null;

/** Mirrors db.Study JSON. */
export type Study = {
  id: string;
  doi: string | null;
  pmid: string | null;
  title: string;
  authors: string[];
  journal: string;
  published_on: string;
  article_url: string;
  open_access_url: string | null;
  study_type: string | null;
  population: string;
  sample_size: number | null;
  duration_weeks: number | null;
  takeaway: string;
  details: string;
  limitations: string;
  status: StudyStatus;
  ai_drafted: boolean;
  reviewed_by: string | null;
  published_at: string | null;
  created_at: string;
  updated_at: string;
  tags: string[];
  draft_state: StudyDraftState;
  draft_error: string | null;
};

/** PUT /admin/studies/{id} body: every editable field. */
export type StudyInput = Omit<Study, "id" | "status" | "ai_drafted" | "reviewed_by" | "published_at" | "created_at" | "updated_at" | "draft_state" | "draft_error">;

/** A paper from the admin feed or lookup (science.Paper + already_imported). */
export type SciencePaper = {
  pmid?: string;
  doi?: string;
  title: string;
  authors: string[];
  journal: string;
  published_on: string;
  publication_types: string[];
  article_url: string;
  open_access: boolean;
  open_access_url?: string;
  already_imported: boolean;
};

export type ScienceFeedPage = { papers: SciencePaper[]; next_cursor: string | null };

/** A study queued for AI drafting (202), or the study the paper already is (409). */
export type StudyDraftResult =
  | { status: "created"; study: Study }
  | { status: "exists"; studyId: string | null };

// ---------------------------------------------------------------------------
// Week planner: GET /week-plan (the caller's own week)
// ---------------------------------------------------------------------------

/** Mirrors handlers.weekPlanEntry. */
export type WeekPlanEntry = {
  workout_id: string;
  editable: boolean;
  archived: boolean;
  /** notes: the scheduled row's notes, sent back when the day moves (PUT replaces them). */
  /** start_time is "HH:MM" in the user's time zone; null for the day as a whole. */
  days: { date: string; scheduled_workout_id: string; start_time?: string | null; notes?: string | null }[];
  unscheduled_count: number;
  queued_workout_ids: string[];
  workout: GoWorkoutDetail;
  logged: { sessions: number; median_sec: number; last_sec: number } | null;
  estimate: { required_sec: number; with_optional_sec: number; unestimated: string[] };
};

/** Mirrors db.WeekPlanOrphan. */
export type WeekPlanOrphan = {
  scheduled_workout_id: string | null;
  queued_workout_id: string | null;
  date: string | null;
  workout_name: string;
};

/** Mirrors weekstats.Count: how often a totals row is trained in the week. */
export type WeekCount = {
  sessions: number;
  days: string[];
  sets: number;
  sessions_with_optional: number;
  sets_with_optional: number;
  /** The workout exercises counted in the row, optional ones included. */
  exercise_ids: string[];
};

/** "legs", "ankle", "pull", "push_shoulder", "core_back", "cardio", "stretching" or "other". */
export type WeekArea = string;

export type WeekExerciseRow = WeekCount & {
  key: string;
  name: string;
  catalog_exercise_id: string | null;
  movement_id: string | null;
  area: WeekArea;
  choice: boolean;
};

export type WeekMovementRow = WeekCount & {
  key: string;
  kind: "family" | "movement" | "exercise";
  name: string;
  family_id: string | null;
  movement_id: string | null;
  area: WeekArea;
  choice: boolean;
};

export type WeekMuscleGroupRow = WeekCount & { muscle_group: string };

export type WeekBodyAreaRow = WeekCount & { area: WeekArea; movements: string[] };

export type WeekWarning = {
  kind: "same_workout_consecutive_days" | "muscle_group_consecutive_days" | "duplicate_exercise_in_workout" | "orphan_schedule";
  message: string;
  workout_ids: string[];
  exercise_ids: string[];
  days: string[];
};

/** Body of POST /my-workouts/{id}/exercises/{exerciseId}/move. */
export type WorkoutMoveRequest = {
  target_workout_id: string;
  section_id: string | null;
  superset_id: string | null;
  /** 1-based among the target section's top-level items; 0 puts it last. */
  position: number;
  copy: boolean;
};

/** Mirrors db.MoveResult: both workouts after a move, and the moved (or copied) exercise's or group's id. */
export type WorkoutMoveResult = {
  id: string;
  source: GoWorkoutDetail;
  target: GoWorkoutDetail;
};

/** Mirrors weekstats.TargetResult: a weekly training target against the week. */
export type WeekTarget = {
  id: string;
  kind: "movement" | "family" | "body_area" | "muscle_group";
  movement_id: string | null;
  family_id: string | null;
  body_area: string | null;
  muscle_group: string | null;
  unit: "sessions" | "sets";
  min_per_week: number | null;
  max_per_week: number | null;
  notes: string | null;
  /** The movement's or family's name, or the body area or muscle group itself. */
  subject_name: string;
  /** From required work; it alone decides status. */
  actual: number;
  actual_with_optional: number;
  status: "under" | "met" | "over";
  /** For a body_area target, the week's activities in its area; null for others. It never decides status. */
  done_outside: number | null;
};

/** Mirrors db.WeekPlanActivity: something done outside a workout, on its local date. */
export type WeekActivity = {
  id: string;
  sport: string;
  name: string;
  local_date: string;
  duration_seconds: number | null;
  distance_meters: number | null;
  elevation_gain_meters: number | null;
  source: "manual" | "strava" | "mountain_project" | "apple_health" | "wahoo";
  /** An imported activity's page at its source; null for a manual one. */
  external_url: string | null;
  /** Not in GET /week-plan; GET /activities/{id} carries it. */
  notes?: string | null;
  /** A day of climbing's routes, in the order climbed; empty for other activities. */
  climbs: ActivityClimb[];
};

/** Mirrors db.ActivityClimb: one route climbed on a day of climbing. */
export type ActivityClimb = {
  id: string;
  activity_id: string;
  position: number;
  route_name: string;
  /** As the source wrote it: "5.10b", "V4". */
  grade: string | null;
  route_type: "sport" | "trad" | "boulder" | "top_rope" | "alpine" | "other";
  style: "lead" | "follow" | "top_rope" | "solo" | "send" | "attempt" | null;
  lead_style: "onsight" | "flash" | "redpoint" | "pinkpoint" | "fell_hung" | null;
  pitches: number;
  length_meters: number | null;
  location: string | null;
  notes: string | null;
  stars: number | null;
  external_url: string | null;
};

/** Mirrors db.ActivityImportResult: what a Mountain Project import did, or in a dry run would do. */
export type MountainProjectImport = {
  dry_run: boolean;
  from: string | null;
  to: string | null;
  days_created: number;
  days_updated: number;
  days_unchanged: number;
  climbs_added: number;
  days: {
    activity_id: string | null;
    external_id: string;
    name: string;
    local_date: string;
    created: boolean;
    climbs: (Omit<ActivityClimb, "id" | "activity_id" | "position"> & { row: number })[];
  }[];
  skipped: { row: number; reason: string }[];
};

/** Mirrors weekstats.DoneOutside: the week's activities, apart from the planned counts. */
export type WeekDoneOutside = {
  sessions: number;
  duration_sec: number;
  by_sport: { sport: string; sessions: number; duration_sec: number; distance_meters: number }[];
  by_body_area: { area: WeekArea; sessions: number; duration_sec: number }[];
};

/** Mirrors handlers.weekPlanResponse. */
export type WeekPlan = {
  week_start: string;
  entries: WeekPlanEntry[];
  orphans: WeekPlanOrphan[];
  totals: {
    required_sec: number;
    with_optional_sec: number;
    by_exercise: WeekExerciseRow[];
    by_movement: WeekMovementRow[];
    by_muscle_group: WeekMuscleGroupRow[];
    by_body_area: WeekBodyAreaRow[];
    done_outside: WeekDoneOutside;
  };
  warnings: WeekWarning[];
  /** The user's weekly training targets against this week. */
  targets: WeekTarget[];
  /** The week's activities, oldest first. */
  activities: WeekActivity[];
};

// ---------------------------------------------------------------------------
// Integrations: GET /integrations (the caller's connected accounts)
// ---------------------------------------------------------------------------

/** Mirrors handlers.integrationStatus. Never a token. */
export type Integration = {
  provider: string;
  /** "oauth": connected through the provider's consent page; "device": from the iPhone app, which sends what it reads (Apple Health). */
  kind?: "oauth" | "device";
  name: string;
  available: boolean;
  connected: boolean;
  status: "connected" | "needs_reconnect" | null;
  account_name: string | null;
  last_sync_at: string | null;
  last_error: string | null;
  /** A new connection's first import is still running. */
  importing: boolean;
  /** How many activities came from the provider. */
  imported_count: number;
};

// ---------------------------------------------------------------------------
// Fetch helpers
// ---------------------------------------------------------------------------

async function get<T>(
  path: string,
  opts?: { token?: string; serverSide?: boolean; cache?: "no-store" },
): Promise<T> {
  const url = base(opts?.serverSide ?? true) + path;
  const headers: HeadersInit = { "Content-Type": "application/json", ...POSE_VERSION_HEADER };
  if (opts?.token) headers["Authorization"] = `Bearer ${opts.token}`;

  const res = await fetch(url, { headers, ...(opts?.cache ? { cache: opts.cache } : { next: { revalidate: 60 } }) });
  if (!res.ok) throw new Error(`GET ${path} → ${res.status}`);
  return res.json() as Promise<T>;
}

async function post<T>(
  path: string,
  body: unknown,
  opts?: { token?: string; serverSide?: boolean },
): Promise<T> {
  const url = base(opts?.serverSide ?? false) + path;
  const headers: HeadersInit = { "Content-Type": "application/json", ...POSE_VERSION_HEADER };
  if (opts?.token) headers["Authorization"] = `Bearer ${opts.token}`;

  const res = await fetch(url, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
  });
  if (!res.ok) throw new Error(`POST ${path} → ${res.status}`);
  return res.json() as Promise<T>;
}

/** Sends a JSON admin request; a failure throws the server's error text. */
async function sendJSON<T>(url: string, method: "POST" | "PUT" | "PATCH" | "DELETE", body?: unknown): Promise<T> {
	const response = await fetch(url, {
		method,
		headers: body === undefined ? undefined : { "Content-Type": "application/json" },
		body: body === undefined ? undefined : JSON.stringify(body),
	});
	if (!response.ok) {
		const text = (await response.text()).trim();
		throw new Error(text || `${method} ${url} → ${response.status}`);
	}
	return (response.status === 204 ? undefined : await response.json()) as T;
}

/** Sends a study admin request; a 409 while the study is drafting reads as such. */
async function sendStudy(url: string, method: "POST" | "PUT", body?: unknown): Promise<Study> {
	const response = await fetch(url, {
		method,
		headers: body === undefined ? undefined : { "Content-Type": "application/json" },
		body: body === undefined ? undefined : JSON.stringify(body),
	});
	if (!response.ok) throw new Error(studyActionError(response.status, await response.text(), method));
	return response.json() as Promise<Study>;
}

/** GETs JSON through the session proxy; a failure throws the server's error text, with the response status attached. */
async function getJSON<T>(url: string): Promise<T> {
	const response = await fetch(url, { cache: "no-store" });
	if (!response.ok) {
		const text = (await response.text()).trim();
		throw Object.assign(new Error(text || `GET ${url} → ${response.status}`), { status: response.status });
	}
	return response.json() as Promise<T>;
}

/** Sends a JSON request through the session proxy; a failure throws the server's error text, with the response status attached. */
async function sendWithStatus<T>(url: string, method: "POST" | "DELETE", body?: unknown): Promise<T> {
	const response = await fetch(url, {
		method,
		headers: body === undefined ? undefined : { "Content-Type": "application/json" },
		body: body === undefined ? undefined : JSON.stringify(body),
	});
	if (!response.ok) {
		const text = (await response.text()).trim();
		throw Object.assign(new Error(text || `${method} ${url} → ${response.status}`), { status: response.status });
	}
	return (response.status === 204 ? undefined : await response.json()) as T;
}

async function lifecycle(url: string, method: "PUT" | "DELETE"): Promise<void> {
	const response = await fetch(url, { method });
	if (response.ok) return;
	const body = await response.text();
	throw new Error(body || `${method} ${url} → ${response.status}`);
}

// ---------------------------------------------------------------------------
// Public endpoints (no auth required)
// ---------------------------------------------------------------------------

export const api = {

  /**
   * Sends a week-planner edit ({ method, path, body? }, path under /levitate/v1)
   * through the session proxy and answers with its status and body text,
   * failing only when the request cannot be made.
   */
  async send(req: { method: string; path: string; body?: unknown }): Promise<{ ok: boolean; status: number; text: string }> {
    const response = await fetch(`/session-api${req.path}`, {
      method: req.method,
      headers: req.body === undefined ? undefined : { "Content-Type": "application/json" },
      body: req.body === undefined ? undefined : JSON.stringify(req.body),
    });
    return { ok: response.ok, status: response.status, text: (await response.text()).trim() };
  },

  /**
   * Sends a Mountain Project tick export (path from importPath) as the
   * multipart form file "file", answering with its status and body text.
   */
  async importTicks(path: string, file: File): Promise<{ ok: boolean; status: number; text: string }> {
    const form = new FormData();
    form.append("file", file);
    const response = await fetch(`/session-api${path}`, { method: "POST", body: form });
    return { ok: response.ok, status: response.status, text: (await response.text()).trim() };
  },

  /** The caller's own workouts: active ones, or only the archived ones. */
  myWorkouts(archived = false): Promise<GoWorkout[]> {
    return getJSON(`/session-api/my-workouts${archived ? "?archived=only" : ""}`);
  },

  /** Moves (or copies) one of the caller's exercises; a 409 means a workout changed since it was read. */
  moveWorkoutExercise(workoutId: string, exerciseId: string, body: WorkoutMoveRequest): Promise<WorkoutMoveResult> {
    return sendWithStatus(`/session-api/my-workouts/${workoutId}/exercises/${exerciseId}/move`, "POST", body);
  },

  /** Moves (or copies) a whole superset or choice group with its members; superset_id is ignored. */
  moveWorkoutSuperset(workoutId: string, supersetId: string, body: WorkoutMoveRequest): Promise<WorkoutMoveResult> {
    return sendWithStatus(`/session-api/my-workouts/${workoutId}/supersets/${supersetId}/move`, "POST", body);
  },

  /** Deletes a group from one of the caller's workouts; its members stay, as standalone exercises. */
  deleteWorkoutSuperset(workoutId: string, supersetId: string): Promise<void> {
    return sendWithStatus(`/session-api/my-workouts/${workoutId}/supersets/${supersetId}`, "DELETE");
  },

  /** Deletes an exercise from one of the caller's workouts. */
  deleteWorkoutExercise(workoutId: string, exerciseId: string): Promise<void> {
    return sendWithStatus(`/session-api/my-workouts/${workoutId}/exercises/${exerciseId}`, "DELETE");
  },

  /** The caller's week from week (a Monday, "YYYY-MM-DD"). A 401 means signed out. */
  weekPlan(week: string): Promise<WeekPlan> {
    return getJSON(`/session-api/week-plan?week_start=${encodeURIComponent(week)}`);
  },

  /** One of the caller's activities, with its notes. */
  activity(id: string): Promise<WeekActivity> {
    return getJSON(`/session-api/activities/${encodeURIComponent(id)}`);
  },

  /** Every provider with the caller's connection to it. A 401 means signed out. */
  integrations(): Promise<Integration[]> {
    return getJSON("/session-api/integrations");
  },

  scienceFeed(query: string, cursor?: string | null): Promise<ScienceFeedPage> {
    const params = new URLSearchParams();
    if (query) params.set("query", query);
    if (cursor) params.set("cursor", cursor);
    return getJSON(`/session-api/admin/science/feed${params.toString() ? `?${params}` : ""}`);
  },

  studyTags(): Promise<string[]> {
    return getJSON("/session-api/studies/tags");
  },

  /** Every study in any status, following the API's cursor. */
  async listAdminStudies(): Promise<Study[]> {
    const studies: Study[] = [];
    let cursor: string | null = null;
    do {
      const params: URLSearchParams = new URLSearchParams({ limit: "100" });
      if (cursor) params.set("cursor", cursor);
      const page: { studies: Study[]; next_cursor: string | null } = await getJSON(`/session-api/admin/studies?${params}`);
      studies.push(...page.studies);
      cursor = page.next_cursor;
    } while (cursor);
    return studies;
  },

  getAdminStudy(id: string): Promise<Study> {
    return getJSON(`/session-api/admin/studies/${id}`);
  },

  /** Queues a paper for Claude to draft into a draft study (202); a paper already imported is "exists". */
  draftStudy(body: { doi: string } | { pmid: string }): Promise<StudyDraftResult> {
    return fetch("/session-api/admin/studies/draft", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then(async (res) => draftResult(res.status, await res.text()) as StudyDraftResult);
  },

	updateStudy(id: string, input: StudyInput) { return sendStudy(`/session-api/admin/studies/${id}`, "PUT", input); },
	publishStudy(id: string) { return sendStudy(`/session-api/admin/studies/${id}/publish`, "POST"); },
	archiveStudy(id: string) { return sendJSON<Study>(`/session-api/admin/studies/${id}/archive`, "POST"); },
	/** Queues a draft study for Claude again (202); also the retry for a failed draft. */
	redraftStudy(id: string) { return sendStudy(`/session-api/admin/studies/${id}/redraft`, "POST"); },
	listCatalogSuggestions(filters: { entity_type?: CatalogSuggestion["entity_type"]; status?: CatalogSuggestion["status"] } = {}): Promise<CatalogSuggestion[]> {
		const params = new URLSearchParams();
		for (const [key, value] of Object.entries(filters)) if (value) params.set(key, value);
		const query = params.toString() ? `?${params}` : "";
		return fetch(`/session-api/admin/catalog-suggestions${query}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/catalog-suggestions → ${res.status}`);
			return res.json() as Promise<CatalogSuggestion[]>;
		});
	},

	getCatalogSuggestion(id: string): Promise<CatalogSuggestion> {
		return fetch(`/session-api/admin/catalog-suggestions/${id}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/catalog-suggestions/${id} → ${res.status}`);
			return res.json() as Promise<CatalogSuggestion>;
		});
	},

	approveCatalogSuggestion(id: string, winnerId?: string, note?: string): Promise<CatalogSuggestion> {
		return fetch(`/session-api/admin/catalog-suggestions/${id}/approve`, {
			method: "PUT",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ ...(winnerId ? { winner_id: winnerId } : {}), ...(note ? { note } : {}) }),
		}).then((res) => {
			if (!res.ok) return res.text().then((body) => Promise.reject(new Error(body || String(res.status))));
			return res.json() as Promise<CatalogSuggestion>;
		});
	},

	rejectCatalogSuggestion(id: string, note: string): Promise<CatalogSuggestion> {
		return fetch(`/session-api/admin/catalog-suggestions/${id}/reject`, {
			method: "PUT",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ note }),
		}).then((res) => {
			if (!res.ok) return res.text().then((body) => Promise.reject(new Error(body || String(res.status))));
			return res.json() as Promise<CatalogSuggestion>;
		});
	},
  /** The app's public config — the App Store link for the invite page. */
  getAppConfig(): Promise<AppConfig> {
    return get<AppConfig>("/app-config", { serverSide: true });
  },

  /**
   * A post's public summary for the share-card page, or null when the post is
   * gone or its author's public cards are off. Never cached: turning public
   * cards off must hide the summary at once.
   */
  async getPublicPost(id: string): Promise<PublicPost | null> {
    const res = await fetch(`${SERVER_BASE}/posts/${id}/public`, { cache: "no-store" });
    if (res.status === 404) return null;
    if (!res.ok) throw new Error(`GET /posts/${id}/public → ${res.status}`);
    return res.json() as Promise<PublicPost>;
  },

  /**
   * Fetch a movement by slug — used by SSR exercise pages. Never cached: a
   * source added, verified or deleted must show on the next load.
   */
  getMovementBySlug(slug: string): Promise<MovementPageResponse> {
    return get<MovementPageResponse>(`/movements/${slug}`, {
      serverSide: true,
      cache: "no-store",
    });
  },

  /** List approved movements with optional search/filter/pagination. Public. */
  listPublicMovements(
    params: MovementCatalogParams,
  ): Promise<MovementCatalogPage> {
    const sp = new URLSearchParams();
    if (params.q) sp.set("q", params.q);
    if (params.category) sp.set("category", params.category);
    if (params.muscle) sp.set("muscle", params.muscle);
    if (params.page) sp.set("page", String(params.page));
    if (params.limit) sp.set("limit", String(params.limit));
    const qs = sp.toString();
    return get<MovementCatalogPage>(`/movements/catalog${qs ? "?" + qs : ""}`, {
      serverSide: false,
    });
  },

  /** List all muscles (public). */
  listMuscles(): Promise<GoMuscle[]> {
    return get<GoMuscle[]>("/muscles", { serverSide: false });
  },

  /** List all catalog movements (requires auth). */
  listMovements(): Promise<GoMovement[]> {
    return fetch("/session-api/movements", { cache: "no-store" }).then(
      (res) => {
        if (!res.ok) throw new Error(`GET /movements → ${res.status}`);
        return res.json() as Promise<GoMovement[]>;
      },
    );
  },

  /** List all approved catalog exercises (requires auth). */
  listExercises(): Promise<GoExercise[]> {
    return fetch("/session-api/exercises", { cache: "no-store" }).then(
      (res) => {
        if (!res.ok) throw new Error(`GET /exercises → ${res.status}`);
        return res.json() as Promise<GoExercise[]>;
      },
    );
  },

  /** One page of published studies, newest first (or best match with q). */
  listStudies(filters: { q?: string; tag?: string; cursor?: string | null } = {}): Promise<{ studies: Study[]; next_cursor: string | null }> {
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(filters)) if (value) params.set(key, value);
    return fetch(`/session-api/studies${params.toString() ? `?${params}` : ""}`, { cache: "no-store" }).then((res) => {
      if (!res.ok) throw new Error(`GET /studies → ${res.status}`);
      return res.json() as Promise<{ studies: Study[]; next_cursor: string | null }>;
    });
  },

  /** A published study; anything else is a 404. */
  getStudy(id: string): Promise<Study> {
    return fetch(`/session-api/studies/${encodeURIComponent(id)}`, { cache: "no-store" }).then((res) => {
      if (!res.ok) throw new Error(`GET /studies/${id} → ${res.status}`);
      return res.json() as Promise<Study>;
    });
  },

  /** List sources for a movement. */
  listSources(movementId: string): Promise<GoMovementSource[]> {
    return get<GoMovementSource[]>(`/movements/${movementId}/sources`, {
      serverSide: true,
    });
  },

  /** List relations for a movement. */
  listRelations(movementId: string): Promise<GoMovementRelationEnriched[]> {
    return get<GoMovementRelationEnriched[]>(
      `/movements/${movementId}/relations`,
      { serverSide: true },
    );
  },

  /** Get contributor reputation (public). */
  getReputation(userId: string): Promise<ContributorReputation> {
    return get<ContributorReputation>(`/contributors/${userId}/reputation`, {
      serverSide: true,
    });
  },

  /** Get the approved revisions a contributor submitted (public). */
  getContributorRevisions(userId: string): Promise<ContributorRevision[]> {
    return get<ContributorRevision[]>(`/contributors/${userId}/revisions`, {
      serverSide: true,
    });
  },

  /**
   * The signed-in user's role, from their own profile. Server-side and never
   * cached: the token makes it per user.
   */
  async getOwnRole(token: string): Promise<UserProfileRole> {
    const res = await fetch(base(true) + "/user-profile", {
      headers: { Authorization: `Bearer ${token}` },
      cache: "no-store",
    });
    if (!res.ok) throw new Error(`GET /user-profile → ${res.status}`);
    return ((await res.json()) as { role: UserProfileRole }).role;
  },

  /** Submit a vote (+1 or -1) on a movement. Requires auth. */
  voteOnMovement(
    movementId: string,
    value: 1 | -1,
    token: string,
  ): Promise<{ score: number }> {
    return post<{ score: number }>(
      `/movements/${movementId}/votes`,
      { value },
      { token },
    );
  },

  /** Submit a revision for a movement, as the signed-in user (session proxy). */
  submitRevision(
    movementId: string,
    body: Partial<MovementRevision>,
  ): Promise<MovementRevision> {
    return sendJSON<MovementRevision>(`/session-api/movements/${movementId}/revisions`, "POST", body);
  },

  /** Add a source to a movement. Admin only (session proxy). */
  addSource(
    movementId: string,
    body: {
      type: string;
      title: string;
      author?: string;
      url?: string;
      publisher?: string;
      published_at?: string;
    },
  ): Promise<MovementSource> {
    return sendJSON<MovementSource>(`/session-api/movements/${movementId}/sources`, "POST", body);
  },

  /** Delete a source. Own or admin (session proxy). */
  deleteSource(movementId: string, sourceId: string): Promise<void> {
    return sendJSON<void>(`/session-api/movements/${movementId}/sources/${sourceId}`, "DELETE");
  },

  /** Mark a source as verified. Admin only (session proxy). */
  verifySource(movementId: string, sourceId: string): Promise<MovementSource> {
    return sendJSON<MovementSource>(`/session-api/movements/${movementId}/sources/${sourceId}/verify`, "PUT");
  },

  // ── Public: revision history ─────────────────────────────────────────────

  /** List approved revisions for a movement (public). */
  listApprovedRevisions(movementId: string): Promise<ApprovedRevision[]> {
    return get<ApprovedRevision[]>(
      `/movements/${movementId}/revisions/approved`,
      {
        serverSide: true,
      },
    );
  },

  /** Get a single approved revision by ID (public). */
  getRevision(movementId: string, revId: string): Promise<ApprovedRevision> {
    return get<ApprovedRevision>(
      `/movements/${movementId}/revisions/${revId}`,
      {
        serverSide: true,
      },
    );
  },

  // ── Admin: exercises ─────────────────────────────────────────────────────

  /** List exercises with optional filters. Requires admin token. */
  listAdminExercises(params: AdminExerciseParams): Promise<GoExercise[]> {
    const sp = new URLSearchParams();
    if (params.catalog_status) sp.set("catalog_status", params.catalog_status);
    if (params.source) sp.set("source", params.source);
    if (params.created_after) sp.set("created_after", params.created_after);
    if (params.limit != null) sp.set("limit", String(params.limit));
    if (params.offset != null) sp.set("offset", String(params.offset));
		if (params.deleted) sp.set("deleted", params.deleted);
    const qs = sp.toString();
    return fetch(`/session-api/admin/exercises${qs ? "?" + qs : ""}`, {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok) throw new Error(`GET /admin/exercises → ${res.status}`);
      return res.json() as Promise<GoExercise[]>;
    });
  },

  /** Get a single exercise by ID. Requires admin token. */
  getAdminExercise(id: string): Promise<GoExercise> {
    return fetch(`/session-api/admin/exercises/${id}`, {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok)
        throw new Error(`GET /admin/exercises/${id} → ${res.status}`);
      return res.json() as Promise<GoExercise>;
    });
  },

  /** Partially update an exercise. Requires admin token. */
  patchAdminExercise(
    id: string,
    body: {
      laterality?: ExerciseLaterality;
      movement_id?: string | null;
      movement_name?: string;
      exercise_type?: string;
      catalog_status?: string;
    },
  ): Promise<GoExercise> {
    const url = `/session-api/admin/exercises/${id}`;
    const headers: HeadersInit = {
      "Content-Type": "application/json",
    };
    return fetch(url, {
      method: "PATCH",
      headers,
      body: JSON.stringify(body),
    }).then((res) => {
      if (!res.ok)
        return res
          .text()
          .then((t) => Promise.reject(new Error(t || String(res.status))));
      return res.json() as Promise<GoExercise>;
    });
  },

  /** Families visible to the admin with their versions, optionally one movement's. */
  listExerciseFamilies(movementId?: string | null): Promise<GoExerciseFamily[]> {
    const query = movementId ? `?movement_id=${encodeURIComponent(movementId)}` : "";
    return fetch(`/session-api/exercise-families${query}`, { cache: "no-store" }).then((res) => {
      if (!res.ok) throw new Error(`GET /exercise-families → ${res.status}`);
      return res.json() as Promise<GoExerciseFamily[]>;
    });
  },

  /** Replaces a catalog family's aliases. */
  patchExerciseFamilyAliases(familyId: string, aliases: string[]): Promise<FamilyAliasesResult> {
    return fetch(`/session-api/admin/exercise-families/${familyId}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ aliases }),
    }).then(async (res): Promise<FamilyAliasesResult> => {
      const text = await res.text();
      const conflict = res.status === 409 ? aliasConflict(text) : null;
      if (conflict) return { status: "conflict", ...conflict };
      if (!res.ok) throw new Error(text || String(res.status));
      return { status: "saved", family: JSON.parse(text) as GoExerciseFamily };
    });
  },

  /** Adds an equipment version of an exercise; an admin's is approved catalog. */
  createExerciseVariant(id: string, body: ExerciseVariantBody): Promise<ExerciseVariantResult> {
    return fetch(`/session-api/exercises/${id}/variants`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then(async (res): Promise<ExerciseVariantResult> => {
      if (res.status === 409) return { status: "exists", exerciseId: variantConflictId(await res.text()) };
      if (!res.ok) return res.text().then((t) => Promise.reject(new Error(t || String(res.status))));
      return { status: "created", exercise: (await res.json()) as GoExercise };
    });
  },

  /** Fully update an exercise. Requires admin token. */
  putAdminExercise(id: string, body: AdminExerciseUpdate): Promise<GoExercise> {
    return fetch(`/session-api/admin/exercises/${id}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then((res) => {
      if (!res.ok) return res.text().then((t) => Promise.reject(new Error(t || String(res.status))));
      return res.json() as Promise<GoExercise>;
    });
  },

	softDeleteExercise(id: string) { return lifecycle(`/session-api/admin/exercises/${id}/soft-delete`, "PUT"); },
	restoreExercise(id: string) { return lifecycle(`/session-api/admin/exercises/${id}/restore`, "PUT"); },
	permanentlyDeleteExercise(id: string) { return lifecycle(`/session-api/admin/exercises/${id}`, "DELETE"); },

  listAdminBandTypes(): Promise<GoBandType[]> {
    return fetch("/session-api/admin/band-types", { cache: "no-store" }).then((res) => {
      if (!res.ok) throw new Error(`GET /admin/band-types → ${res.status}`);
      return res.json() as Promise<GoBandType[]>;
    });
  },

  listAdminMachineTypes(): Promise<GoMachineType[]> {
    return fetch("/session-api/admin/machine-types", { cache: "no-store" }).then((res) => {
      if (!res.ok) throw new Error(`GET /admin/machine-types → ${res.status}`);
      return res.json() as Promise<GoMachineType[]>;
    });
  },

	createAdminBandType(input: BandTypeInput) { return sendJSON<GoBandType>("/session-api/admin/band-types", "POST", input); },
	updateAdminBandType(id: string, input: BandTypeInput) { return sendJSON<GoBandType>(`/session-api/admin/band-types/${id}`, "PUT", input); },
	/** Takes the band out of the public catalog (is_custom = true); exercises keep their link. */
	softDeleteAdminBandType(id: string) { return sendJSON<GoBandType>(`/session-api/admin/band-types/${id}/soft-delete`, "PUT"); },
	approveBandType(id: string) { return sendJSON<GoBandType>(`/session-api/admin/band-types/${id}/approve`, "PUT"); },
	rejectBandType(id: string, note: string) { return sendJSON<GoBandType>(`/session-api/admin/band-types/${id}/reject`, "PUT", { note }); },

	createAdminMachineType(input: MachineTypeInput) { return sendJSON<GoMachineType>("/session-api/admin/machine-types", "POST", input); },
	updateAdminMachineType(id: string, input: MachineTypeInput) { return sendJSON<GoMachineType>(`/session-api/admin/machine-types/${id}`, "PUT", input); },
	softDeleteAdminMachineType(id: string) { return sendJSON<GoMachineType>(`/session-api/admin/machine-types/${id}/soft-delete`, "PUT"); },
	approveMachineType(id: string) { return sendJSON<GoMachineType>(`/session-api/admin/machine-types/${id}/approve`, "PUT"); },
	rejectMachineType(id: string, note: string) { return sendJSON<GoMachineType>(`/session-api/admin/machine-types/${id}/reject`, "PUT", { note }); },

	listAdminGyms(): Promise<GoGym[]> { return fetch("/session-api/admin/gyms", { cache: "no-store" }).then((res) => { if (!res.ok) throw new Error(`GET /admin/gyms → ${res.status}`); return res.json() as Promise<GoGym[]>; }); },
	createAdminGym(input: GymInput) { return sendJSON<GoGym>("/session-api/admin/gyms", "POST", input); },
	updateAdminGym(id: string, input: GymInput) { return sendJSON<GoGym>(`/session-api/admin/gyms/${id}`, "PUT", input); },
	deleteAdminGym(id: string) { return sendJSON<void>(`/session-api/admin/gyms/${id}`, "DELETE"); },
	approveGym(id: string) { return sendJSON<GoGym>(`/session-api/admin/gyms/${id}/approve`, "PUT"); },
	rejectGym(id: string, note: string) { return sendJSON<GoGym>(`/session-api/admin/gyms/${id}/reject`, "PUT", { note }); },
	mergeAdminGym(id: string, into: string) { return sendJSON<GoGym>(`/session-api/admin/gyms/${id}/merge`, "POST", { into }); },
	getGymInventory(id: string): Promise<GymInventory> { return fetch(`/session-api/gyms/${id}/inventory`, { cache: "no-store" }).then((res) => { if (!res.ok) throw new Error(`GET /gyms/${id}/inventory → ${res.status}`); return res.json(); }); },
	replaceGymInventory(id: string, input: GymInventoryInput) { return sendJSON<GymInventory>(`/session-api/admin/gyms/${id}/inventory`, "PUT", input); },
	listPendingGymInventory(): Promise<GymInventoryItem[]> { return fetch("/session-api/admin/gym-inventory?status=pending", { cache: "no-store" }).then((res) => { if (!res.ok) throw new Error(`GET /admin/gym-inventory → ${res.status}`); return res.json(); }); },
	approveGymInventory(id: string) { return sendJSON<GymInventoryItem>(`/session-api/admin/gym-inventory/${id}/approve`, "PUT"); },
	rejectGymInventory(id: string) { return sendJSON<GymInventoryItem>(`/session-api/admin/gym-inventory/${id}/reject`, "PUT"); },

	listReferenceList(list: ReferenceListKey): Promise<ReferenceItem[]> {
		return fetch(`/session-api/admin/reference-lists/${list}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/reference-lists/${list} → ${res.status}`);
			return res.json() as Promise<ReferenceItem[]>;
		});
	},
	createReferenceItem(list: ReferenceListKey, input: ReferenceItemInput) { return sendJSON<ReferenceItem>(`/session-api/admin/reference-lists/${list}`, "POST", input); },
	updateReferenceItem(list: ReferenceListKey, id: string, input: ReferenceItemInput) { return sendJSON<ReferenceItem>(`/session-api/admin/reference-lists/${list}/${id}`, "PUT", input); },
	/** Refused with 409 while anything references the entry; deactivate it instead. */
	deleteReferenceItem(list: ReferenceListKey, id: string) { return sendJSON<void>(`/session-api/admin/reference-lists/${list}/${id}`, "DELETE"); },

  listEquipment(): Promise<GoEquipment[]> {
    return fetch("/session-api/equipment", { cache: "no-store" }).then((res) => {
      if (!res.ok) throw new Error(`GET /equipment → ${res.status}`);
      return res.json() as Promise<GoEquipment[]>;
    });
  },

  // ── Admin: movements ────────────────────────────────────────────────────

  /** List catalog-submissions (pending movements/band-types/machine-types). Requires admin token. */
  listCatalogSubmissions(): Promise<CatalogSubmissions> {
    return fetch("/session-api/admin/catalog-submissions", {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok)
        throw new Error(`GET /admin/catalog-submissions → ${res.status}`);
      return res.json() as Promise<CatalogSubmissions>;
    });
  },

  /** List movements with optional admin filters. Requires admin token. */
  listAdminMovements(params: AdminMovementParams): Promise<GoMovement[]> {
    const sp = new URLSearchParams();
    if (params.catalog_status) sp.set("catalog_status", params.catalog_status);
    if (params.source) sp.set("source", params.source);
    if (params.created_after) sp.set("created_after", params.created_after);
    if (params.q) sp.set("q", params.q);
		if (params.deleted) sp.set("deleted", params.deleted);
    const qs = sp.toString();
    return fetch(`/session-api/admin/movements${qs ? "?" + qs : ""}`, {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok) throw new Error(`GET /admin/movements → ${res.status}`);
      return res.json() as Promise<GoMovement[]>;
    });
  },

  /** Get a single movement by ID. Requires admin token. */
  getAdminMovement(id: string, _legacyToken?: string): Promise<GoMovement> {
    return fetch(`/session-api/admin/movements/${id}`, {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok)
        throw new Error(`GET /admin/movements/${id} → ${res.status}`);
      return res.json() as Promise<GoMovement>;
    });
  },

  /** Partially update a movement. Requires admin token. */
  patchAdminMovement(
    id: string,
    body: {
      name?: string;
      category?: string;
      video_url?: string | null;
      notes?: string | null;
      instructions?: string[];
    },
    _legacyToken?: string,
  ): Promise<GoMovement> {
    const url = `/session-api/admin/movements/${id}`;
    const headers: HeadersInit = {
      "Content-Type": "application/json",
    };
    return fetch(url, {
      method: "PATCH",
      headers,
      body: JSON.stringify(body),
    }).then((res) => {
      if (!res.ok)
        return res
          .text()
          .then((t) => Promise.reject(new Error(t || String(res.status))));
      return res.json() as Promise<GoMovement>;
    });
  },

  /** Update all editable movement fields. Requires admin token. */
  putAdminMovement(
    id: string,
    body: {
      name: string;
      category: string;
      muscle_links: Array<{ name: string; is_primary: boolean }>;
      icon: string;
      video_url: string | null;
      notes: string | null;
      photo?: string | null;
      instructions: string[];
      secondary_muscles: string[];
      common_mistakes: string | null;
      cues: string | null;
      catalog_note: string | null;
    },
    _legacyToken?: string,
  ): Promise<GoMovement> {
    const url = `/session-api/admin/movements/${id}`;
    return fetch(url, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }).then((res) => {
      if (!res.ok)
        return res
          .text()
          .then((t) => Promise.reject(new Error(t || String(res.status))));
      return res.json() as Promise<GoMovement>;
    });
  },

  /** Approve a movement (set catalog_status=approved). Requires admin token. */
  approveMovement(id: string, _legacyToken?: string): Promise<GoMovement> {
    return fetch(`/session-api/admin/movements/${id}/approve`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: "{}",
    }).then((res) => {
      if (!res.ok)
        throw new Error(`PUT /admin/movements/${id}/approve → ${res.status}`);
      return res.json() as Promise<GoMovement>;
    });
  },

  /** Reject a movement with a review note. Requires admin token. */
  rejectMovement(
    id: string,
    note: string,
    _legacyToken?: string,
  ): Promise<GoMovement> {
    return fetch(`/session-api/admin/movements/${id}/reject`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ note }),
    }).then((res) => {
      if (!res.ok)
        throw new Error(`PUT /admin/movements/${id}/reject → ${res.status}`);
      return res.json() as Promise<GoMovement>;
    });
  },

	softDeleteMovement(id: string) { return lifecycle(`/session-api/admin/movements/${id}/soft-delete`, "PUT"); },
	restoreMovement(id: string) { return lifecycle(`/session-api/admin/movements/${id}/restore`, "PUT"); },
	permanentlyDeleteMovement(id: string) { return lifecycle(`/session-api/admin/movements/${id}`, "DELETE"); },

  // ── Admin: workouts ──────────────────────────────────────────────────────

  /** Get a single workout with full exercises/supersets. Requires admin token. */
  getAdminWorkout(id: string, _legacyToken?: string): Promise<GoWorkoutDetail> {
    return fetch(`/session-api/admin/workouts/${id}`, {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok) throw new Error(`GET /admin/workouts/${id} → ${res.status}`);
      return res.json() as Promise<GoWorkoutDetail>;
    });
  },

  /** Partially update a catalog workout. Requires admin token. */
  patchAdminWorkout(
    id: string,
    body: {
      name?: string;
      workout_type?: string;
      default_session_mode?: string;
      default_rest_duration?: number;
      setup_duration?: number;
      notes?: string | null;
      sport_id?: string | null;
      edit_permission?: string;
      catalog_status?: string;
      catalog_note?: string | null;
    },
    _legacyToken?: string,
  ): Promise<GoWorkout> {
    const url = `/session-api/admin/workouts/${id}`;
    const headers: HeadersInit = {
      "Content-Type": "application/json",
    };
    return fetch(url, {
      method: "PATCH",
      headers,
      body: JSON.stringify(body),
    }).then((res) => {
      if (!res.ok)
        return res
          .text()
          .then((t) => Promise.reject(new Error(t || String(res.status))));
      return res.json() as Promise<GoWorkout>;
    });
  },

  listSports(): Promise<GoSport[]> {
    return fetch("/session-api/sports", { cache: "no-store" }).then((res) => {
      if (!res.ok) throw new Error(`GET /sports → ${res.status}`);
      return res.json() as Promise<GoSport[]>;
    });
  },

  listAdminWorkouts(params: AdminWorkoutParams): Promise<GoWorkout[]> {
    const qs = new URLSearchParams();
    if (params.catalog_status) qs.set("catalog_status", params.catalog_status);
    if (params.source) qs.set("source", params.source);
    if (params.created_after) qs.set("created_after", params.created_after);
    if (params.limit !== undefined) qs.set("limit", String(params.limit));
    if (params.offset !== undefined) qs.set("offset", String(params.offset));
		if (params.deleted) qs.set("deleted", params.deleted);
    const q = qs.toString();
    return fetch(`/session-api/admin/workouts${q ? "?" + q : ""}`, {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok) throw new Error(`GET /admin/workouts → ${res.status}`);
      return res.json() as Promise<GoWorkout[]>;
    });
  },

	// ── Admin: progressions ──────────────────────────────────────────────────

	listAdminProgressions(): Promise<AdminProgression[]> {
		return fetch("/session-api/admin/progressions", { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/progressions → ${res.status}`);
			return res.json() as Promise<AdminProgression[]>;
		});
	},
	getAdminProgression(id: string): Promise<AdminProgressionDetail> {
		return fetch(`/session-api/admin/progressions/${id}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/progressions/${id} → ${res.status}`);
			return res.json() as Promise<AdminProgressionDetail>;
		});
	},
	setProgressionMarketplace(id: string, isMarketplace: boolean): Promise<AdminProgression> {
		return sendJSON(`/session-api/admin/progressions/${id}`, "PATCH", { is_marketplace: isMarketplace });
	},
	deleteAdminProgression(id: string): Promise<void> {
		return lifecycle(`/session-api/admin/progressions/${id}`, "DELETE");
	},

	// ── Admin: poses ───────────────────────────────────────────────

	listAdminPoses(query: string): Promise<{ poses: AdminPoseEntry[]; total: number }> {
		return getJSON(`/session-api/admin/poses?${query}`);
	},
	getAdminPose(kind: AdminPoseEntry["kind"], id: string): Promise<AdminPoseEntry> {
		return getJSON(`/session-api/admin/poses/${kind}/${id}`);
	},
	sendPoseRequest(request: PoseRequest): Promise<AdminPoseEntry> {
		return sendJSON(request.url, request.method, request.body);
	},

	// ── Admin: users ─────────────────────────────────────────────────────────

	listAdminUsers(params: { q?: string; limit?: number; offset?: number } = {}): Promise<{ users: AdminUser[]; total: number }> {
		const query = new URLSearchParams();
		if (params.q) query.set("q", params.q);
		if (params.limit !== undefined) query.set("limit", String(params.limit));
		if (params.offset !== undefined) query.set("offset", String(params.offset));
		const suffix = query.toString() ? `?${query}` : "";
		return fetch(`/session-api/admin/users${suffix}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/users → ${res.status}`);
			return res.json() as Promise<{ users: AdminUser[]; total: number }>;
		});
	},
	getAdminUser(id: string): Promise<AdminUserDetail> {
		return fetch(`/session-api/admin/users/${id}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/users/${id} → ${res.status}`);
			return res.json() as Promise<AdminUserDetail>;
		});
	},
	updateAdminUser(id: string, update: AdminUserUpdate): Promise<AdminUserDetail> {
		return sendJSON(`/session-api/admin/users/${id}`, "PATCH", update);
	},
	setAdminUserEntitlements(id: string, grants: AdminEntitlementGrant[]): Promise<AdminUserDetail> {
		return sendJSON(`/session-api/admin/users/${id}/entitlements`, "PUT", grants);
	},
	removeAdminUserEntitlement(id: string, axis: AdminEntitlement["axis"]): Promise<AdminUserDetail> {
		return sendJSON(`/session-api/admin/users/${id}/entitlements/${axis}`, "DELETE");
	},
	getAdminUserDeletePreview(id: string): Promise<AdminUserDeletePreview> {
		return fetch(`/session-api/admin/users/${id}/delete-preview`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/users/${id}/delete-preview → ${res.status}`);
			return res.json() as Promise<AdminUserDeletePreview>;
		});
	},
	deleteAdminUser(id: string): Promise<void> {
		return sendJSON(`/session-api/admin/users/${id}`, "DELETE");
	},

	// ── Admin: exercise flags ────────────────────────────────────────────────

	listExerciseFlags(): Promise<ExerciseFlag[]> {
		return fetch(`/session-api/admin/catalog-flags?item_type=exercise`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/catalog-flags → ${res.status}`);
			return res.json() as Promise<ExerciseFlag[]>;
		});
	},
	listFlagsForExercise(id: string): Promise<ExerciseFlag[]> {
		return fetch(`/session-api/admin/exercises/${id}/flags`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/exercises/${id}/flags → ${res.status}`);
			return res.json() as Promise<ExerciseFlag[]>;
		});
	},
	/** Resolves every open flag on the exercise. */
	resolveExerciseFlags(id: string, action: ExerciseFlagAction): Promise<{ resolved: number }> {
		return sendJSON(`/session-api/admin/exercises/${id}/flags/resolve`, "PUT", { action });
	},

	// ── Admin: bug reports ─────────────────────────────────────────

	listBugReports(query: string): Promise<{ bug_reports: BugReport[]; total: number }> {
		return fetch(`/session-api/admin/bug-reports?${query}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/bug-reports → ${res.status}`);
			return res.json() as Promise<{ bug_reports: BugReport[]; total: number }>;
		});
	},
	getBugReport(id: string): Promise<BugReport> {
		return fetch(`/session-api/admin/bug-reports/${id}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`GET /admin/bug-reports/${id} → ${res.status}`);
			return res.json() as Promise<BugReport>;
		});
	},
	bugReportScreenshotURL(id: string): string {
		return `/session-api/admin/bug-reports/${id}/screenshot`;
	},
	triageBugReport(id: string, triage: BugReportTriage): Promise<BugReport> {
		return sendJSON(`/session-api/admin/bug-reports/${id}`, "PUT", triage);
	},

	softDeleteWorkout(id: string) { return lifecycle(`/session-api/admin/workouts/${id}/soft-delete`, "PUT"); },
	restoreWorkout(id: string) { return lifecycle(`/session-api/admin/workouts/${id}/restore`, "PUT"); },
	permanentlyDeleteWorkout(id: string) { return lifecycle(`/session-api/admin/workouts/${id}`, "DELETE"); },

	bulkDeletePreview(entity: CatalogDeleteEntity, ids: string[]): Promise<BulkDeletePreviewMap> {
		return fetch(`/session-api/admin/${entity}/bulk-delete-preview`, {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ ids }),
		}).then((res) => {
			if (!res.ok) throw new Error(`Could not preview ${entity}.`);
			return res.json() as Promise<BulkDeletePreviewMap>;
		});
	},

	bulkDeleteCatalog(entity: CatalogDeleteEntity, items: Array<Record<string, unknown>>): Promise<BulkDeleteResult> {
		return fetch(`/session-api/admin/${entity}/bulk-delete`, {
			method: "DELETE",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify(items),
		}).then((res) => {
			if (!res.ok) throw new Error(`Could not delete ${entity}.`);
			return res.json() as Promise<BulkDeleteResult>;
		});
	},

	// ── Admin: deletion archive ─────────────────────────────────────────────

	/** List archived rows for one entity, newest deletion first. Admin only. */
	listArchive(entity: CatalogDeleteEntity, params: { q?: string; limit?: number; offset?: number } = {}): Promise<ArchiveRow[]> {
		const query = new URLSearchParams();
		if (params.q) query.set("q", params.q);
		if (params.limit !== undefined) query.set("limit", String(params.limit));
		if (params.offset !== undefined) query.set("offset", String(params.offset));
		const suffix = query.toString() ? `?${query}` : "";
		return fetch(`/session-api/admin/${entity}/archive${suffix}`, { cache: "no-store" }).then((res) => {
			if (!res.ok) throw new Error(`Could not load the ${entity} archive.`);
			return res.json() as Promise<ArchiveRow[]>;
		});
	},

	/**
	 * Destroys one archived row — the last stored copy of its content, and the
	 * only irreversible action in the catalog. A 409 means the original delete
	 * did not fully resolve the movement's denormalized snapshots, so purging
	 * would claim a trademark removal that did not happen; report which table
	 * still holds a copy instead of a bare failure.
	 */
	purgeArchive(entity: CatalogDeleteEntity, id: string): Promise<void> {
		return fetch(`/session-api/admin/${entity}/archive/${id}/purge`, { method: "DELETE" }).then(async (res) => {
			if (res.ok) return;
			if (res.status === 409) {
				const body = (await res.json().catch(() => null)) as { offending_counts?: Record<string, number> } | null;
				throw new Error(purgeBlockedMessage(body?.offending_counts));
			}
			if (res.status === 404) throw new Error("Already purged — refresh the list.");
			throw new Error("Could not purge this archived row.");
		});
	},

  // ── Admin: revision review queue ────────────────────────────────────────

  /** List all pending revisions across all movements. Requires admin token. */
  listPendingRevisions(): Promise<PendingRevisionDetail[]> {
    return fetch("/session-api/admin/revisions", { cache: "no-store" }).then(
      (res) => {
        if (!res.ok) throw new Error(`GET /admin/revisions → ${res.status}`);
        return res.json() as Promise<PendingRevisionDetail[]>;
      },
    );
  },

  /** Get a single revision with full movement context. Requires admin token. */
  getPendingRevision(
    revId: string,
    _legacyToken?: string,
  ): Promise<PendingRevisionDetail> {
    return fetch(`/session-api/admin/revisions/${revId}`, {
      cache: "no-store",
    }).then((res) => {
      if (!res.ok)
        throw new Error(`GET /admin/revisions/${revId} → ${res.status}`);
      return res.json() as Promise<PendingRevisionDetail>;
    });
  },

  /** Approve a pending revision. Requires admin token. */
  approveRevision(
    movementId: string,
    revId: string,
    _legacyToken?: string,
  ): Promise<MovementRevision> {
    return fetch(
      `/session-api/movements/${movementId}/revisions/${revId}/approve`,
      {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: "{}",
      },
    ).then(async (res) => {
      if (res.status === 409) throw new Error((await res.text()).trim());
      if (!res.ok)
        throw new Error(
          `PUT /movements/${movementId}/revisions/${revId}/approve → ${res.status}`,
        );
      return res.json() as Promise<MovementRevision>;
    });
  },

  /** Reject a pending revision with a review note. Requires admin token. */
  rejectRevision(
    movementId: string,
    revId: string,
    note: string,
    _legacyToken?: string,
  ): Promise<MovementRevision> {
    return fetch(
      `/session-api/movements/${movementId}/revisions/${revId}/reject`,
      {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ note }),
      },
    ).then((res) => {
      if (!res.ok)
        throw new Error(
          `PUT /movements/${movementId}/revisions/${revId}/reject → ${res.status}`,
        );
      return res.json() as Promise<MovementRevision>;
    });
  },
};
