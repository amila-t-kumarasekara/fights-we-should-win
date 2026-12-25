export type Game = { first: boolean; blue: boolean; actions: string[]; winner?: "us" | "them" };
export type Series = Game[];
export const emptyGame = (): Game => ({first: true, blue: true, actions: []});

// A drafts first, regardless of map side. Lowercase steps are bans.
const order = "abababABBAABbabaBAAB";

export function turn(g: Game, index = g.actions.length) {
  const step = order[index];
  if (!step) return;
  return {us: (step.toUpperCase() === "A") === g.first, ban: step === step.toLowerCase()};
}

export function selections(g: Game, us: boolean, ban: boolean) {
  return g.actions.filter((_, i) => {
    const t = turn(g, i);
    return t?.us === us && t.ban === ban
  });
}

export function locks(series: Series) {
  return series.slice(0, -1).flatMap(g => g.actions.filter((_, i) => !turn(g, i)!.ban));
}

export function winner(series: Series) {
  for (const key of ["us", "them"] as const) if (series.filter(g => g.winner === key).length >= 3) return key;
}

export function choose(series: Series, champion: string): Series {
  const g = series.at(-1)!;
  if (!champion || g.winner || !turn(g) || locks(series).includes(champion) || g.actions.includes(champion)) return series;
  return [...series.slice(0, -1), {...g, actions: [...g.actions, champion]}];
}

export function finish(series: Series, result: "us" | "them"): Series {
  const g = series.at(-1)!;
  if (g.winner || turn(g)) return series;
  const done = [...series.slice(0, -1), {...g, winner: result}];
  return winner(done) || done.length === 5 ? done : [...done, emptyGame()];
}

export function undo(series: Series): Series {
  const g = series.at(-1)!;
  if (g.winner) return [...series.slice(0, -1), {...g, winner: undefined}];
  if (!g.actions.length && series.length > 1) return undo(series.slice(0, -1));
  return [...series.slice(0, -1), {...g, actions: g.actions.slice(0, -1)}];
}

export function validSeries(series: Series, pool: string[]): boolean {
  if (!Array.isArray(series) || !series.length || series.length > 5) return false;
  const used = new Set<string>();
  for (const [i, g] of series.entries()) {
    if (!g || typeof g.first !== "boolean" || typeof g.blue !== "boolean" || !Array.isArray(g.actions) || g.actions.length > 20 ||
      new Set(g.actions).size !== g.actions.length || g.actions.some(c => !pool.includes(c) || used.has(c))) return false;
    if (g.winner && (!["us", "them"].includes(g.winner) || g.actions.length !== 20)) return false;
    if (i < series.length - 1 && (!g.winner || winner(series.slice(0, i + 1)))) return false;
    for (const c of [...selections(g, true, false), ...selections(g, false, false)]) used.add(c);
  }
  return true;
}
