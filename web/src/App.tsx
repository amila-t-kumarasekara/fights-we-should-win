import { NavLink, Route, Routes } from "react-router-dom";
import { useApp } from "./state";
import Dashboard from "./pages/Dashboard";
import ShouldWin from "./pages/ShouldWin";
import FightReplay from "./pages/FightReplay";
import Report from "./pages/Report";
import Coach from "./pages/Coach";
import FanMode from "./pages/FanMode";
import Method from "./pages/Method";

const YEARS = [
  { v: "2026", l: "2026 season" },
  { v: "2025", l: "2025 season" },
  { v: "", l: "All seasons" },
];

function Logo() {
  return (
    <svg className="logo" viewBox="0 0 32 32" aria-hidden>
      <rect width="32" height="32" rx="7" fill="#1b2330" />
      <path d="M6 26 26 6" stroke="#263142" strokeWidth="5" />
      <circle cx="11" cy="21" r="4.5" fill="#4c9aff" />
      <circle cx="21" cy="11" r="4.5" fill="#ff5f5f" />
      <circle cx="16" cy="16" r="3" fill="#f5b841" />
    </svg>
  );
}

export default function App() {
  const { teams, teamId, setTeam, scope, setScope } = useApp();
  return (
    <div className="shell">
      <header className="topbar">
        <div className="brand">
          <Logo />
          Fights We Should Win
        </div>
        <nav className="nav">
          <NavLink to="/" end>Dashboard</NavLink>
          <NavLink to="/should-win">Should-win fights</NavLink>
          <NavLink to="/report">Opponent report</NavLink>
          <NavLink to="/coach">Ask the coach</NavLink>
          <NavLink to="/call-the-fight">Call the Fight</NavLink>
          <NavLink to="/method">Method</NavLink>
        </nav>
        <div className="controls">
          <select
            aria-label="Our team"
            value={teamId}
            onChange={(e) => {
              const t = teams.find((x) => x.team_id === e.target.value);
              if (t) setTeam(t.team_id, t.name);
            }}
          >
            {!teams.some((t) => t.team_id === teamId) && teamId && <option value={teamId}>…</option>}
            {teams.map((t) => (
              <option key={t.team_id} value={t.team_id}>
                {t.name} ({t.leagues})
              </option>
            ))}
          </select>
          <select
            aria-label="Season"
            value={scope.year ?? ""}
            onChange={(e) => setScope({ ...scope, year: e.target.value, split: "" })}
          >
            {YEARS.map((y) => (
              <option key={y.v} value={y.v}>{y.l}</option>
            ))}
          </select>
        </div>
      </header>
      <main>
        <Routes>
          <Route path="/" element={<Dashboard />} />
          <Route path="/should-win" element={<ShouldWin />} />
          <Route path="/fights/:id" element={<FightReplay />} />
          <Route path="/report" element={<Report />} />
          <Route path="/coach" element={<Coach />} />
          <Route path="/call-the-fight" element={<FanMode />} />
          <Route path="/method" element={<Method />} />
          <Route path="*" element={<div className="empty">Page not found.</div>} />
        </Routes>
      </main>
    </div>
  );
}
