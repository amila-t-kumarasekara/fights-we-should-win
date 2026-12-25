// Fictional cases only. Both conditions use these same 12 rows per opponent.
export const conditions = ["Available", "Banned"] as const;
export type Condition = typeof conditions[number];
export type Mode = "Table" | "Scouting";
type Row = { status: Condition; name: string };
export type TrialTask = { club: "Ember" | "Tide"; mode: Mode };

export const cases = {
  Ember: {
    target: "Finch",
    rows: makeRows(["Finch → Pike", "Elm → Ash", "Pike → Ash", "Finch → Elm", "Ash → Elm"],
      [1, -2, 4, -3, 1, 1, -3, 5, -2, 1, -2, 1])
  },
  Tide: {
    target: "Moth",
    rows: makeRows(["Wren → Oak", "Moth → Oak", "Moth → Bay", "Bay → Wren", "Oak → Bay"],
      [-4, 3, -1, 2, -4, 3, -5, -4, 3, -4, 2, -4])
  }
};

function makeRows(names: string[], keys: number[]): Row[] {
  return keys.map(k => ({status: k > 0 ? "Available" : "Banned", name: names[Math.abs(k) - 1]}));
}

export function counts(club: TrialTask["club"], condition: Condition) {
  const groups = new Map<string, number>();
  const rows = cases[club].rows.filter(r => r.status === condition);
  for (const {name} of rows) groups.set(name, (groups.get(name) ?? 0) + 1);
  const pairs = Array.from(groups, ([name, games]) => ({name, games})).sort((a, b) => b.games - a.games);
  return {pairs, total: rows.length};
}

export function assign(code: string): TrialTask[] {
  if (!/^C[0-9]{3}$/.test(code) || code === "C000") throw Error("Invalid session code");
  const arm = (Number(code.slice(1)) - 1) % 4;
  return [0, 1].map(i => ({
    club: arm % 2 === i ? "Ember" : "Tide",
    mode: (arm < 2) === (i === 0) ? "Table" : "Scouting"
  }));
}

export type Answer = { pair: string; hits: number; total: number };
export type Attempt = TrialTask & { answers: Answer[]; ms: number; interrupted: boolean };
export const version = "opener-1";
export type RecordFile = {
  version: typeof version; code: string; role: "Coach" | "Analyst"; consent: boolean;
  attempts: Attempt[]; usefulness: number;
};

export function grade(attempt: Attempt) {
  return conditions.reduce((score, key, i) => {
    const {pairs, total} = counts(attempt.club, key);
    const a = attempt.answers[i];
    return score + Number(a.pair === pairs[0].name) + Number(a.hits === pairs[0].games && a.total === total);
  }, 0);
}

function between(n: number, max: number) {
  return Number.isSafeInteger(n) && n >= 1 && n <= max
}

// Imported JSON bypasses TypeScript. Even the string "false" is truthy.
function hasConsent(value: unknown): value is true {
  return value === true;
}

export function validate(record: RecordFile) {
  if (!record || record.version !== version || !hasConsent(record.consent) || typeof record.code !== "string" ||
    !["Coach", "Analyst"].includes(record.role) || !between(record.usefulness, 5) ||
    !Array.isArray(record.attempts) || record.attempts.length !== 2) throw Error("Invalid study record");
  const plan = assign(record.code);
  record.attempts.forEach((a, i) => {
    if (a.club !== plan[i].club || a.mode !== plan[i].mode || !between(a.ms, Number.MAX_SAFE_INTEGER) ||
      typeof a.interrupted !== "boolean" || !Array.isArray(a.answers) || a.answers.length !== 2 ||
      a.answers.some(r => !r || !cases[a.club].rows.some(row => row.name === r.pair) ||
        !between(r.hits, 12) || !between(r.total, 12) || r.hits > r.total)) throw Error("Invalid timed attempt");
  });
}

export function summarize(files: RecordFile[], verified: Set<string>) {
  const seen = new Set<string>();
  const coaches = [] as { table: Attempt; scouting: Attempt; usefulness: number; arm: number }[];
  let interrupted = 0, unverified = 0, analysts = 0;
  for (const f of files) {
    validate(f);
    if (seen.has(f.code)) throw Error("Duplicate session code");
    seen.add(f.code);
    if (f.role !== "Coach") {
      analysts++;
      continue
    }
    if (!verified.has(f.code)) {
      unverified++;
      continue
    }
    if (f.attempts.some(a => a.interrupted)) {
      interrupted++;
      continue
    }
    const [a, b] = f.attempts;
    coaches.push({
      table: a.mode === "Table" ? a : b,
      scouting: a.mode === "Table" ? b : a,
      usefulness: f.usefulness,
      arm: (Number(f.code.slice(1)) - 1) % 4
    });
  }
  const n = coaches.length;
  const base = {includedCoaches: n, excluded: {analysts, unverified, interrupted}};
  if (!n) return {...base, conclusion: "No verified coach outcomes."};
  const median = (values: number[]) => {
    const v = values.sort((a, b) => a - b);
    return (v[Math.floor((n - 1) / 2)] + v[Math.floor(n / 2)]) / 2;
  };
  const stats = (k: "table" | "scouting") => ({
    medianSeconds: median(coaches.map(c => c[k].ms)) / 1000,
    correct: coaches.reduce((s, c) => s + grade(c[k]), 0), possible: 4 * n
  });
  return {
    ...base, table: stats("table"), scouting: stats("scouting"),
    medianSecondsSaved: median(coaches.map(c => c.table.ms - c.scouting.ms)) / 1000,
    fasterWithEqualOrBetterScore: coaches.filter(c => c.table.ms > c.scouting.ms && grade(c.scouting) >= grade(c.table)).length,
    medianUsefulness: median(coaches.map(c => c.usefulness)),
    assignments: [0, 1, 2, 3].map(arm => coaches.filter(c => c.arm === arm).length)
  };
}
