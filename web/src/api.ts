// Typed client for the Go REST API (internal/query is the source of truth).

export interface Scope {
  league?: string;
  split?: string;
  year?: string;
  last_n?: number;
}

export interface TeamSummary {
  team_id: string;
  name: string;
  leagues: string;
  series: number;
  games: number;
  fights: number;
  won: number;
  lost: number;
  win_rate: number;
  expected_wins: number;
  fpae: number;
  fpae_per_game: number;
  should_win_lost: number;
  favored: number;
  last_played: string;
}

export interface FightRow {
  fight_id: string;
  series_id: string;
  game_id: string;
  game_no: number;
  date: string;
  league: string;
  split: string;
  stage: string;
  team_id: string;
  team_name: string;
  opponent_id: string;
  opponent_name: string;
  side: "blue" | "red";
  minute: number;
  zone: string;
  zone_label: string;
  kind: string;
  p_win: number;
  result: "won" | "lost" | "even";
  kills_for: number;
  kills_against: number;
  gold_lead_k: number;
  objectives_for: string;
  objectives_against: string;
  objective_up: string;
  tags: string[];
  tag_labels: string[];
  won_game: boolean;
  should_win: boolean;
  cx: number;
  cy: number;
}

export interface FightPage {
  total: number;
  fights: FightRow[];
}

export interface Contribution {
  feature: string;
  label: string;
  value: number;
  logit: number;
}

export interface KillEvent {
  seq: number;
  t: number;
  killer_id: string;
  killer: string;
  killer_champion: string;
  killer_side: string;
  victim_id: string;
  victim: string;
  victim_champion: string;
  victim_side: string;
  assists: string[];
  kx: number;
  ky: number;
  vx: number;
  vy: number;
}

export interface PlayerInFight {
  player_id: string;
  name: string;
  champion: string;
  side: "blue" | "red";
  joined_t: number;
  pre_x: number;
  pre_y: number;
  net_worth: number;
  level: number;
  ult_ready: boolean;
  hp_pct: number;
  died: boolean;
  died_t: number;
  kills: number;
  near_at_start: boolean;
}

export interface SideInfo {
  team_id: string;
  name: string;
  kills: number;
  objectives: string;
  score: number;
  p_win: number;
  tags: string[];
  tag_labels: string[];
}

export interface FightDetail {
  fight_id: string;
  series_id: string;
  game_id: string;
  game_no: number;
  date: string;
  league: string;
  split: string;
  stage: string;
  t_start: number;
  t_end: number;
  cx: number;
  cy: number;
  zone: string;
  zone_label: string;
  kind: string;
  outcome: "blue" | "red" | "even";
  objective_up: string;
  blue: SideInfo;
  red: SideInfo;
  model_version: string;
  contributions: Contribution[];
  features: Record<string, number>;
  kills: KillEvent[];
  players: PlayerInFight[];
  objectives: { t: number; type: string; side: string; x: number; y: number }[] | null;
  game_winner_team_id: string;
  prev_fight_id?: string;
  next_fight_id?: string;
  thresholds: Record<string, number>;
}

export interface Bucket {
  key: string;
  label: string;
  fights: number;
  won: number;
  win_rate: number;
  expected_wins: number;
  fpae: number;
  should_win_lost: number;
  share: number;
  league_share?: number;
  league_win_rate?: number;
}

export interface TagCount {
  tag: string;
  label: string;
  count: number;
  share: number;
}

export interface HeatPoint {
  fight_id: string;
  x: number;
  y: number;
  result: string;
  p_win: number;
}

export interface SeriesPoint {
  series_id: string;
  date: string;
  opponent: string;
  games: number;
  fights: number;
  fights_per_game: number;
  fpae: number;
  win_rate: number;
}

export interface Baseline {
  teams: number;
  games: number;
  fights: number;
  fights_per_game: number;
  blue_win_rate: number;
  favored_win_rate: number;
  should_win_lost_per_game: number;
  fpae_per_game_sd: number;
  by_zone: Bucket[];
  by_minute: Bucket[];
  by_gold_state: Bucket[];
}

export interface Profile {
  team: TeamSummary;
  scope: Scope;
  by_zone: Bucket[];
  by_minute: Bucket[];
  by_gold_state: Bucket[];
  loss_tags: TagCount[] | null;
  heat: HeatPoint[] | null;
  trend: SeriesPoint[] | null;
  picks: { champion: string; games: number; win_rate: number }[] | null;
  league_baseline: Baseline;
  fights_per_game: number;
  top_should_win: FightRow[];
}

export interface Report {
  opponent: Profile;
  us?: TeamSummary;
  head_to_head?: { series: number; fights: number; our_wins: number; our_fpae: number; recent: FightRow[] | null };
  fpae_rank: number;
  league_teams: number;
  insights: string[] | null;
}

export interface Split {
  league: string;
  split: string;
  series: number;
  first: string;
  last: string;
}

export interface CalBin {
  bin: string;
  n: number;
  mean_p: number;
  win_rate: number;
  gap: number;
}

export interface ModelMetrics {
  model: string;
  n: number;
  log_loss: number;
  brier: number;
  auc: number;
  max_calibration_gap: number;
  calibration: CalBin[];
}

export interface Meta {
  model: {
    version: string;
    fights: number;
    teamfights: number;
    games: number;
    series: number;
    metrics?: {
      C: number;
      train_fights: number;
      oof?: ModelMetrics;
      oof_gold_only?: ModelMetrics;
      heldout?: ModelMetrics;
      heldout_gold_only?: ModelMetrics;
      gate2_beats_baseline?: boolean;
      gate2_calibrated?: boolean;
    };
    features?: string[];
    coef?: number[];
    labels?: Record<string, string>;
    tag_coverage?: { should_win_lost: number; tagged: number; share: number; by_tag: TagCount[] };
  };
  agent_enabled: boolean;
  agent?: { enabled: boolean; provider?: string; model?: string };
  should_win_p: number;
}

export interface CoachAnswer {
  text: string;
  citations: string[];
  tool_calls: { name: string; input: unknown; error?: string; ms: number }[];
  provider: string;
  model: string;
}

function qs(params: Record<string, string | number | boolean | undefined>): string {
  const u = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== "" && v !== false && v !== 0) u.set(k, String(v));
  }
  const s = u.toString();
  return s ? "?" + s : "";
}

async function get<T>(path: string): Promise<T> {
  const r = await fetch(path);
  if (!r.ok) {
    const body = await r.json().catch(() => ({}));
    throw new Error(body.error || `${r.status} ${r.statusText}`);
  }
  return r.json();
}

const scopeQ = (s: Scope) => ({ league: s.league, split: s.split, year: s.year, lastN: s.last_n });

export const api = {
  meta: () => get<Meta>("/api/meta"),
  splits: () => get<Split[]>("/api/splits"),
  teams: (s: Scope, name?: string) => get<TeamSummary[]>("/api/teams" + qs({ ...scopeQ(s), name })),
  team: (id: string, s: Scope) => get<TeamSummary>(`/api/teams/${id}` + qs(scopeQ(s))),
  fights: (id: string, s: Scope, f: Record<string, string | number | boolean | undefined>) =>
    get<FightPage>(`/api/teams/${id}/fights` + qs({ ...scopeQ(s), ...f })),
  profile: (id: string, s: Scope) => get<Profile>(`/api/teams/${id}/profile` + qs(scopeQ(s))),
  report: (id: string, vs: string, s: Scope) => get<Report>(`/api/teams/${id}/report` + qs({ ...scopeQ(s), vs })),
  fight: (id: string) => get<FightDetail>(`/api/fights/${id}`),
  coach: async (question: string, history: { role: string; text: string }[], team: string): Promise<CoachAnswer> => {
    const r = await fetch("/api/coach", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ question, history, team }),
    });
    const body = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(body.error || `${r.status}`);
    return body;
  },
};

// ---------- formatting ----------

export const pct = (v: number, d = 0) => `${(100 * v).toFixed(d)}%`;
export const signed = (v: number, d = 1) => `${v >= 0 ? "+" : "−"}${Math.abs(v).toFixed(d)}`;
export const mmss = (s: number) => {
  const m = Math.floor(s / 60);
  const ss = Math.floor(s % 60);
  return `${m}:${ss.toString().padStart(2, "0")}`;
};
