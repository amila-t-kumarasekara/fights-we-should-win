import { useState } from "react";
import { api, pct, signed } from "../api";
import type { Ctx } from "../App";
import { FightCard, Loader, ShareBars, Stat, useLoad } from "../components/ui";
import { RiftMap, px, py } from "../components/RiftMap";

export function Report({ ctx, oppId }: { ctx: Ctx; oppId?: string }) {
  const team = ctx.team!;
  const candidates = ctx.teams.filter((t) => t.team_id !== team.team_id)
    .sort((a, b) => b.last_played.localeCompare(a.last_played));
  const [opp, setOpp] = useState(candidates.find(t=>t.team_id===oppId)?.team_id || candidates[0]?.team_id || "");
  const [lastN, setLastN] = useState(10);
  const st = useLoad(() => (opp ? api.report(opp, team.team_id, lastN) : Promise.reject(new Error("Pick an opponent"))), [opp, team.team_id, lastN]);

  return (
    <section className="opponent-report">
      <div className="head">
        <div>
          <h1>Opponent report</h1>
          <p>{team.name} vs {candidates.find(t=>t.team_id===opp)?.name} · Last {lastN} series</p>
        </div>
        <div className="row">
          <select value={opp} onChange={(e) => { setOpp(e.target.value); location.hash = `#/report/${e.target.value}`; }}>
            {candidates.map((t) => <option key={t.team_id} value={t.team_id}>{t.name}</option>)}
          </select>
          <select value={lastN} onChange={(e) => setLastN(+e.target.value)}>
            {[5, 10, 20, 50].map((n) => <option key={n} value={n}>Last {n} series</option>)}
          </select>
          <a className="btn primary" href={`#/scout/${opp}`}>Scout the draft →</a>
          <button className="btn" onClick={() => print()}>Print summary</button>
        </div>
      </div>
      <Loader state={st}>
        {() => {
          const r = st.data!;
          const t = r.profile.team;
          const lg = r.profile.league;
          return (
            <div className="stack report-body">
              <div className="grid g4">
                <Stat hero v={signed(t.fpae)} l={<>{t.name} FPAE over {t.fights} teamfights ({signed(t.fpae_per_10, 2)} per 10)</>} tone={t.fpae >= 0 ? "pos" : "neg"} />
                <Stat v={pct(t.win_rate)} l="teamfight win rate" />
                <Stat v={pct(t.favored_loss_rate)} l={<>lose when favored · league {lg ? pct(lg.favored_loss_rate) : "—"}</>} />
                <Stat v={r.head_to_head ? `${r.head_to_head.opponent_wins}/${r.head_to_head.fights}` : "—"} l={<>teamfights won vs {team.name} (all time){r.head_to_head ? `, FPAE ${signed(r.head_to_head.opponent_fpae)}` : ""}</>} />
              </div>

              <section className="card report-gold">
                <h3>Teamfight win rate by gold lead</h3>
                <div className="gold-states">{r.by_gold_state.map((b,i)=><div key={b.key}>
                  <div className="small muted">{["3k+ behind","1–3k behind","Within 1k","1–3k ahead","3k+ ahead"][i]}</div>
                  <strong>{b.fights ? pct(b.win_rate) : "—"}</strong> <small>({b.wins}/{b.fights})</small>
                </div>)}</div>
                {!!r.fpae_rank && <p className="small muted">All-time FPAE per game · {t.name} ranks {r.fpae_rank} of {r.league_teams} in {r.rank_league}</p>}
              </section>
              <div className="card callout">
                <ul className="insights">{r.summary.map((s, i) => <li key={i}>{s}</li>)}</ul>
              </div>

              <div className="grid g-main">
                <div className="card">
                  <h3>Where {t.name} fight</h3>
                  <ShareBars buckets={r.profile.by_zone.filter((b) => b.fights > 0 || b.league_share > 0.03)} />
                </div>
                <div className="card">
                  <h3>Fight map · last {r.last_n} series</h3>
                  <RiftMap label={false}>
                    {(r.heat || []).map((h) => (
                      <a key={h.fight_id} href={`#/fight/${h.fight_id}?team=${opp}`}>
                        <circle cx={px(h.x)} cy={py(h.y)} r={9} fill={h.won ? "var(--win)" : h.won === false ? "var(--loss)" : "var(--ink-3)"} opacity={0.6}>
                          <title>{`${h.minute} min · ${pct(h.p_win)} · ${h.won === null ? "even" : h.won ? "won" : "lost"}`}</title>
                        </circle>
                      </a>
                    ))}
                  </RiftMap>
                  <div className="legend" style={{ marginTop: 8 }}>
                    <span><i style={{ background: "var(--win)", borderRadius: 9 }} />{t.name} won</span>
                    <span><i style={{ background: "var(--loss)", borderRadius: 9 }} />{t.name} lost</span>
                  </div>
                </div>
              </div>

              <div className="grid g2">
                <div className="card">
                  <h3>When {t.name} fight</h3>
                  <ShareBars buckets={r.profile.by_minute} label={(k) => `${k} min`} />
                </div>
                <div className="card">
                  <h3>Draft · last {r.last_n} series</h3>
                  <div className="muted small" style={{ marginBottom: 6 }}>Most picked</div>
                  <div className="row" style={{ gap: 6 }}>{(r.picks ?? []).map((c) => <span key={c.champion} className="chip blue">{c.champion} ×{c.count}</span>)}</div>
                  <div className="muted small" style={{ margin: "12px 0 6px" }}>Most banned by them</div>
                  <div className="row" style={{ gap: 6 }}>{(r.bans ?? []).map((c) => <span key={c.champion} className="chip red">{c.champion} ×{c.count}</span>)}</div>
                </div>
              </div>

              <div className="grid g2 no-print">
                <div className="card">
                  <h3>Fights they stole (won at ≤35%)</h3>
                  <div className="stack" style={{ gap: 8 }}>{r.steals.map((f) => <FightCard key={f.fight_id} f={f} />)}</div>
                  {r.steals.length === 0 && <div className="empty">None in this window.</div>}
                </div>
                <div className="card">
                  <h3>Favored fights they threw</h3>
                  <div className="stack" style={{ gap: 8 }}>{r.throws.map((f) => <FightCard key={f.fight_id} f={f} />)}</div>
                  {r.throws.length === 0 && <div className="empty">None in this window.</div>}
                </div>
              </div>

              {r.head_to_head && r.head_to_head.recent.length > 0 && (
                <div className="card no-print">
                  <h3>Recent teamfights vs {team.name}</h3>
                  <div className="grid g2">{r.head_to_head.recent.map((f) => <FightCard key={f.fight_id} f={f} />)}</div>
                </div>
              )}
            </div>
          );
        }}
      </Loader>
    </section>
  );
}
