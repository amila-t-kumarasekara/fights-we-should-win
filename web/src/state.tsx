import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api, type Meta, type Scope, type TeamSummary } from "./api";

interface AppState {
  teamId: string;
  teamName: string;
  setTeam: (id: string, name: string) => void;
  scope: Scope;
  setScope: (s: Scope) => void;
  teams: TeamSummary[];
  meta: Meta | null;
}

const Ctx = createContext<AppState | null>(null);

function load<T>(key: string, fallback: T): T {
  try {
    const v = localStorage.getItem(key);
    return v ? (JSON.parse(v) as T) : fallback;
  } catch {
    return fallback;
  }
}

function save(key: string, v: unknown) {
  try {
    localStorage.setItem(key, JSON.stringify(v));
  } catch {
    /* storage unavailable: fine */
  }
}

export function AppProvider({ children }: { children: ReactNode }) {
  const [team, setTeamState] = useState(() => load("fws.team", { id: "", name: "" }));
  const [scope, setScopeState] = useState<Scope>(() => load("fws.scope", { year: "2026" }));
  const [teams, setTeams] = useState<TeamSummary[]>([]);
  const [meta, setMeta] = useState<Meta | null>(null);

  useEffect(() => {
    api.meta().then(setMeta).catch(() => setMeta(null));
  }, []);

  useEffect(() => {
    api
      .teams({ year: scope.year, split: scope.split, league: scope.league })
      .then((ts) => {
        const sorted = [...ts].sort((a, b) => a.name.localeCompare(b.name));
        setTeams(sorted);
        if (!team.id) {
          const c9 = sorted.find((t) => t.name === "Cloud9 Kia") ?? sorted[0];
          if (c9) setTeamState({ id: c9.team_id, name: c9.name });
        }
      })
      .catch(() => setTeams([]));
  }, [scope.year, scope.split, scope.league]); // eslint-disable-line react-hooks/exhaustive-deps

  const setTeam = useCallback((id: string, name: string) => {
    setTeamState({ id, name });
    save("fws.team", { id, name });
  }, []);
  const setScope = useCallback((s: Scope) => {
    setScopeState(s);
    save("fws.scope", s);
  }, []);

  const value = useMemo(
    () => ({ teamId: team.id, teamName: team.name, setTeam, scope, setScope, teams, meta }),
    [team, setTeam, scope, setScope, teams, meta],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function useApp(): AppState {
  const v = useContext(Ctx);
  if (!v) throw new Error("useApp outside provider");
  return v;
}

/** useAsync runs an async loader when deps change and tracks loading/error. */
export function useAsync<T>(fn: () => Promise<T>, deps: unknown[]): { data: T | null; error: string | null; loading: boolean } {
  const [state, setState] = useState<{ data: T | null; error: string | null; loading: boolean }>({
    data: null,
    error: null,
    loading: true,
  });
  useEffect(() => {
    let live = true;
    setState((s) => ({ ...s, loading: true, error: null }));
    fn()
      .then((data) => live && setState({ data, error: null, loading: false }))
      .catch((e: Error) => live && setState({ data: null, error: e.message, loading: false }));
    return () => {
      live = false;
    };
  }, deps); // eslint-disable-line react-hooks/exhaustive-deps
  return state;
}
