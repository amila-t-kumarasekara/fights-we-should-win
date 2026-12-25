import { api, pct, signed, zoneName } from "../api";
import type { Ctx } from "../App";
import { FightCard, Loader, ShareBars, Stat, TrendChart, useLoad } from "../components/ui";
import { RiftMap, px, py } from "../components/RiftMap";

export function Dashboard({ ctx }: { ctx: Ctx }) {
  const team = ctx.team!;
  const prof = useLoad(() => api.profile(team.team_id, ctx.scope), [team.team_id, JSON.stringify(ctx.scope)]);
  const sw = useLoad(() => api.fights(team.team_id, { ...ctx.scope, shouldWin: true, limit: 200 }), [team.team_id, JSON.stringify(ctx.scope)]);

  return (
    <>
      <div className="head">
        <div>
          <h1>{team.name}</h1>
          <p>Teamfights {scopeLabel(ctx)} · retrospective estimates based on the setup around the first kill.</p>
        </div>
        <div className="row">
          <a className="btn" href="#/should-win">Review fights</a><a className="btn primary" href="#/scout">Prepare next match →</a>
        </div>
      </div>
      <Loader state={prof}>
        {() => {
          const p = prof.data!;
          const t = p.team;
          const lg = p.league;
          return (
            <div className="stack">
              <div className="grid g4">
                <Stat hero v={t.should_win_lost} l={<>fights favored (≥65%) and lost, of {t.favored} favored</>} tone={t.should_win_lost ? "neg" : undefined} />
                <Stat v={signed(t.fpae)} l={<>FPAE: fight wins above expected ({t.wins} won vs {t.expected_wins.toFixed(1)} expected)</>} tone={t.fpae >= 0 ? "pos" : "neg"} />
                <Stat v={pct(t.favored_loss_rate)} l={<>lost when favored · league {lg ? pct(lg.favored_loss_rate) : "—"}</>} tone={lg && t.favored_loss_rate > lg.favored_loss_rate ? "neg" : "pos"} />
                <Stat v={(t.fights / Math.max(1, t.games)).toFixed(1)} l={<>teamfights per game ({t.fights} in {t.games} games) · league {lg?.fights_per_game.toFixed(1)}</>} />
              </div>

              {p.insights.length > 0 && (
                <div className="card callout">
                  <ul className="insights">{p.insights.map((s, i) => <li key={i}>{s}</li>)}</ul>
                </div>
              )}

              <div className="grid g-main">
                <div className="card">
                  <h3>Where they fight · should-win losses by zone</h3>
                  <ShareBars buckets={p.by_zone.filter((b) => b.fights > 0 || b.league_share > 0.03)} onPick={(z) => (location.hash = `#/should-win?zone=${z}`)} />
                </div>
                <div className="card">
                  <h3>Should-win losses on the map</h3>
                  <RiftMap label={false}>
                    {(sw.data || []).map((f) => (
                      <a key={f.fight_id} href={`#/fight/${f.fight_id}?team=${f.team_id}`}>
                        <circle cx={px(f.x)} cy={py(f.y)} r={10 + (f.p_win - 0.65) * 40} fill="var(--loss)" opacity={0.7} stroke="var(--panel)" strokeWidth={2}>
                          <title>{`${f.opp_name} · ${pct(f.p_win)} · ${zoneName(f.zone)}`}</title>
                        </circle>
                      </a>
                    ))}
                  </RiftMap>
                  <p className="small faint" style={{ marginBottom: 0 }}>Each dot is a fight {team.name} were favored in and lost; bigger = more favored. Click to replay.</p>
                </div>
              </div>

              <div className="grid g2">
                <div className="card">
                  <h3>When they fight (game minute)</h3>
                  <ShareBars buckets={p.by_minute} label={(k) => `${k} min`} />
                </div>
                <div className="card">
                  <h3>Signals in favored losses</h3>
                  <table>
                    <thead><tr><th>Loss tag</th><th className="num">Fights</th><th className="num">Share</th><th className="num">League</th></tr></thead>
                    <tbody>
                      {p.should_win_loss_tags.map((tg) => (
                        <tr key={tg.tag} className="click" onClick={() => (location.hash = `#/should-win?tag=${tg.tag}`)}>
                          <td>{tg.label}</td><td className="num">{tg.count}</td><td className="num">{pct(tg.share)}</td>
                          <td className="num faint">{pct(tg.league_share)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  <p className="small faint" style={{ marginBottom: 0 }}>Tags are rule-based and can overlap. "League" is the share among every team's should-win losses in the same scope.</p>
                </div>
              </div>

              {p.trend && p.trend.length > 1 && (
                <div className="card">
                  <h3>Cumulative FPAE by series (bars: should-win losses)</h3>
                  <TrendChart points={p.trend.map((s) => ({ x: s.date, y: s.fpae, bar: s.should_win_lost, label: `${s.date} vs ${s.opponent}: FPAE ${signed(s.fpae)}, ${s.should_win_lost} should-win losses, ${s.fights_per_game} fights/game` }))} />
                </div>
              )}

              <div className="card">
                <div className="row" style={{ marginBottom: 12 }}><h3 style={{ margin: 0 }}>Most-favored fights they lost</h3><span className="spacer" /><a href="#/should-win">See all →</a></div>
                <div className="grid g2">{p.top_should_win.map((f) => <FightCard key={f.fight_id} f={f} />)}</div>
                {p.top_should_win.length === 0 && <div className="empty">No should-win losses in this scope.</div>}
              </div>
            </div>
          );
        }}
      </Loader>
    </>
  );
}

export function scopeLabel(ctx: Ctx) {
  const s = ctx.scope;
  if (s.year) return `in the ${s.year} season`;
  if (s.event) return `in ${s.event}`;
  if (s.lastN) return `in the last ${s.lastN} series`;
  return "across all data";
}
