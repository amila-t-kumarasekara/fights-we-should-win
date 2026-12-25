import {useState} from "react";
import {mmss,zoneName,type Rotation} from "../api";
import {RiftMap,px,py} from "../components/RiftMap";

export function RotationPanel({rows,team}:{rows:Rotation[];team:string}){
  const routes=rows.filter(r=>r.route?.length);
  const [index,set]=useState(0);
  const selected=routes[index]??routes[0];
  const points=selected?.route??[];
  const samples=rows.filter(r=>r.nearby!==null);
  const grouped=samples.filter(r=>r.nearby!>=3);
  const topside=routes.map(r=>r.route?.find(p=>p.mark===240)).filter(p=>!!p);
  return <section className="card macro">
    <div className="route-map">
      <RiftMap label={false}>
        {routes.map((r,i)=><polyline key={i} fill="none" points={r.route!.map(p=>[px(p.x),py(p.y)].join(",")).join(" ")}
          stroke="var(--ink-2)" opacity={Math.min(.22,4/routes.length)} strokeWidth={9}/>)}
        <polyline fill="none" points={points.map(p=>[px(p.x),py(p.y)].join(",")).join(" ")} stroke="var(--accent)" strokeDasharray="23 10" strokeWidth={12}/>
        {points.map(p=><g transform={`translate(${px(p.x)},${py(p.y)})`} key={p.mark}>
          <circle r="44" fill="var(--accent)" stroke="var(--panel)" strokeWidth={5}/>
          <text fill="var(--panel)" textAnchor="middle" y={17} fontWeight="bold" fontSize="50">{p.mark/60}</text>
        </g>)}
      </RiftMap>
    </div>
    <div className="stack">
      <div className="row"><h2>Jungle routes · {team}</h2><span className="spacer"/>
        {!!routes.length && <select aria-label="Route example" value={routes.indexOf(selected)} onChange={e=>set(+e.target.value)}>
          {routes.map((r,i)=><option key={i} value={i}>{r.date} · G{r.game} · {r.side}</option>)}
        </select>}</div>
      <div className="route-times">{points.map(p=><div key={p.mark}><b>{mmss(p.mark)}</b><br/>{zoneName(p.zone)}</div>)}</div>
      <div className="grid g2">
        <div><h3>Upper half at 4:00</h3><strong>{topside.length?topside.filter(p=>p.y>p.x).length+" / "+topside.length:"No samples"}</strong>
          <div className="muted">Jungler above the mid lane diagonal</div></div>
        <div><h3>First dragon setup</h3><strong>{samples.length?grouped.length+" / "+samples.length:"No samples"}</strong>
          <div className="muted">3+ nearby 30s before the take{grouped.length?` · secured ${grouped.filter(r=>r.secured).length} of those ${grouped.length}`:""}</div></div>
      </div>
      <div className="small muted">Lines connect observed positions for the inferred jungler. Missing samples are excluded. Nearby means alive within 3,000 units of dragon.</div>
    </div>
  </section>
}
