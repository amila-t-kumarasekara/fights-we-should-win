// Typed client for the Go REST API.

export interface Reason { feature: string; label: string; value: number; contrib: number }

export interface FightRow {
  fight_id: string; game_id: string; series_id: string; game_no: number;
  league: string; event: string; stage: string; date: string;
  team_id: string; team_name: string; opp_id: string; opp_name: string; side: "blue" | "red";
  kind: string; t_start: number; t_end: number; zone: string; x: number; y: number;
  p_win: number; won: boolean | null; kills_for: number; kills_against: number;
  tags: string[]; game_won: boolean; should_win: boolean; reasons?: Reason[];
}

export interface TeamSummary {
  team_id: string; name: string; leagues: string[]; series: number; games: number;
  fights: number; wins: number; win_rate: number; expected_wins: number; fpae: number;
  fpae_per_10: number; favored: number; should_win_lost: number; favored_loss_rate: number; last_played: string;
}

export interface Bucket {
  key: string; fights: number; wins: number; win_rate: number; expected_wins: number; fpae: number;
  favored: number; should_win_lost: number; share: number; league_share: number; league_win_rate: number;
}

export interface TagCount { tag: string; label: string; count: number; share: number; league_share: number }

export interface SeriesPoint {
  series_id: string; date: string; event: string; opponent: string; games: number; fights: number;
  fights_per_game: number; wins: number; fpae: number; should_win_lost: number;
}

export interface Baselines {
  teams: number; games: number; fights: number; fights_per_game: number;
  favored_win_rate: number; favored_loss_rate: number; fpae_per_10_stddev: number;
  by_zone: Bucket[]; by_minute: Bucket[]; top_fpae: TeamSummary[]; bottom_fpae: TeamSummary[];
}

export interface Profile {
  team: TeamSummary; by_zone: Bucket[]; by_minute: Bucket[]; should_win_loss_tags: TagCount[];
  trend: SeriesPoint[] | null; top_should_win: FightRow[]; insights: string[]; league?: Baselines;
}

export interface PlayerRef { slot: number; player_id: string; name: string; champion: string; side: string; team_id: string }
export interface KillEvent { t: number; killer: number; victim: number; assists: number[]; kx: number; ky: number; vx: number; vy: number }
export interface FramePlayer { s: number; x: number; y: number; a: boolean; hp: number; nw: number; lv: number; u: boolean }
export interface Frame { t: number; p: FramePlayer[] }
export interface Participant { slot: number; kills: number; deaths: number; assists: number; arrival_t: number; near_at_start: boolean; net_worth: number }
export interface ObjectiveRow { t: number; type: string; subtype: string; side: string; x: number; y: number }

export interface FightDetail extends FightRow {
  nearby_deaths:number;
  blue_name: string; red_name: string; blue_id: string; red_id: string; p_win_blue: number;
  outcome: "blue" | "red" | "even"; tags_blue: string[]; tags_red: string[]; obj_blue: string[]; obj_red: string[];
  players: PlayerRef[]; kills: KillEvent[]; participants: Participant[]; frames: Frame[] | null;
  objectives: ObjectiveRow[] | null; features: Record<string, number>; all_reasons: Reason[];
  game_minute: number; explanation: string; tag_labels: Record<string, string>;
}

export interface HeatPoint { fight_id: string; x: number; y: number; won: boolean | null; p_win: number; minute: number }
export interface ChampCount { champion: string; count: number }

export interface OpponentReport {
  by_gold_state: Bucket[]; fpae_rank: number; league_teams: number; rank_league: string;
  profile: Profile; last_n: number; heat: HeatPoint[] | null; picks: ChampCount[]; bans: ChampCount[];
  steals: FightRow[]; throws: FightRow[]; summary: string[];
  head_to_head?: { fights: number; opponent_wins: number; opponent_fpae: number; recent: FightRow[]; our_team: string; our_team_id: string };
}

export interface CalBin { lo: number; hi: number; n: number; mean_p: number; win_rate: number }
export interface Metrics { log_loss: number; brier: number; auc: number; n: number }

export interface Meta {
  model_version: string; features: string[]; labels: Record<string, string>;
  holdout: { temporal?: {cutoff:string;train_series:number;test_series:number;model:Metrics;gold_only:Metrics}; model: Metrics; gold_only: Metrics; oof: Metrics; calibration: CalBin[]; max_calibration_gap: number };
  trained_on: { fights: number; series: number };
  counts: Record<string, number>; leagues: string[];
  events: { event: string; league: string; year: number; series: number }[];
  should_win_p: number; review_tags: Record<string,number>; tag_labels: Record<string, string>;
}

export interface ToolCall { name: string; input: unknown; ok: boolean; summary: string; ms: number }
export interface AgentAnswer { text: string; citations: string[]; tool_calls: ToolCall[]; model: string; stop_note?: string }

declare global {
  interface Window {practiceRequest?:(path:string,options?:RequestInit)=>Promise<Response>}
}
export function request(path:string,options?:RequestInit){
  return window.practiceRequest?window.practiceRequest(path,options):fetch(path,options);
}

async function get<T>(path: string): Promise<T> {
  const r = await request(path);
  if (!r.ok) {
    const body = await r.json().catch(() => ({}));
    throw new Error(body.error || `${r.status} ${r.statusText}`);
  }
  return r.json();
}

const qs = (p: object) => {
  const u = new URLSearchParams();
  for (const [k, v] of Object.entries(p as Record<string, unknown>)) if (v !== undefined && v !== "" && v !== false && v !== 0) u.set(k, String(v));
  const s = u.toString();
  return s ? `?${s}` : "";
};

export interface Scope { year?: number; event?: string; league?: string; lastN?: number }

export const api = {
  meta: () => get<{ meta: Meta; agent: boolean; provider?:string; agent_model?:string }>("/api/meta"),
  teams: (p: { league?: string; year?: number; event?: string; q?: string } = {}) => get<TeamSummary[]>(`/api/teams${qs(p)}`),
  fights: (team: string, p: Scope & { shouldWin?: boolean; outcome?: string; zone?: string; tag?: string; opp?: string; sort?: string; limit?: number; minP?: number; maxP?: number }) =>
    get<FightRow[]>(`/api/teams/${team}/fights${qs(p)}`),
  profile: (team: string, s: Scope) => get<Profile>(`/api/teams/${team}/profile${qs(s)}`),
  report: (team: string, vs?: string, lastN?: number) => get<OpponentReport>(`/api/teams/${team}/report${qs({ vs, lastN })}`),
  fight: (id: string) => get<FightDetail>(`/api/fights/${id}`),
  fanFight: () => get<FightDetail>("/api/fan/fight"),
  ask: async (question: string, history: { role: string; text: string }[], team: string, opponent: string): Promise<AgentAnswer> => {
    const r = await fetch("/api/agent/ask", {
      method: "POST", headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ question, history, team, opponent }),
    });
    const body = await r.json().catch(() => ({}));
    if (!r.ok) throw new Error(body.error || `${r.status}`);
    return body;
  },
};

// ---------- formatting ----------
export const pct = (v: number, d = 0) => `${(v * 100).toFixed(d)}%`;
export const signed = (v: number, d = 1) => `${v >= 0 ? "+" : "−"}${Math.abs(v).toFixed(d)}`;
export const mmss = (t: number) => `${Math.floor(t / 60)}:${String(Math.floor(t % 60)).padStart(2, "0")}`;
export const zoneName = (z: string) => z.replace(/_/g, " ");
export const shortDate = (s: string) => new Date(s).toLocaleDateString(undefined, { timeZone:"UTC", month: "short", day: "numeric", year: "numeric" });

export type Results = {games: number; wins: number; losses: number; even: number};
export type Example = {id: string; date: string; game: number; zone: string; time: number; won: boolean | null};
export type Pattern = Results & {name: string; examples: Example[]};
export type Meeting = {id: string; date: string};
export type Advice = {title: string; evidence: string; action: string; examples: Example[]};
export type Rotation={date:string;game:number;side:string;nearby:number|null;secured:boolean;route:{x:number;y:number;mark:number;zone:string}[]|null};
export type Scout = Results & {
  rotations:Rotation[]|null;
  series: number; patches: string[]; meetings: Meeting[]; target?: Meeting;
  actual?: Results & {picks: string[]; bans: string[]; against: string[]; first: boolean; examples: Example[] | null};
  openers: Pattern[]; first: Pattern[]; picks: Pattern[]; bans: Pattern[];
  pairs: Pattern[]; players: Pattern[]; zones: Pattern[]; advice: Advice[];
};
export const champions = () => get<string[]>("/api/champions");
export const scouting = (opponent: string, filter: object) =>
  get<Scout>(`/api/teams/${opponent}/scout${qs(filter)}`);
export const draftPool = (team:string, vs:string, game:number) =>
  get<import("./planner").Pool>(`/api/teams/${team}/draft${qs({vs,game})}`);
