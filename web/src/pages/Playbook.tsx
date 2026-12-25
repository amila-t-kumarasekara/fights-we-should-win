import {useState,useEffect} from "react";
import {mmss, zoneName, type Advice, type FightDetail} from "../api";
import {keyFor, useSaved, warning} from "../storage";
import {Summary, useDraft} from "./Draft";
import type {Match} from "./Prep";

import {isPin,mergeNotes,readPacket,type Packet} from "../handoff";
import type {Pin} from "../brief";

function useBook(us: string, them: string) {
  return useSaved<Pin[]>(keyFor(us, them, "notes"), [], v => Array.isArray(v) && v.every(isPin));
}

export function SaveAdvice({match, items, scope}: { match: Match; items: Advice[]; scope: string }) {
  const [notes, save, failed] = useBook(match.us, match.them);
  const pins = items.map(a => ({
    title: a.title, body: a.evidence + " " + a.action, source: scope,
    url: a.examples.length ? `#/fight/${a.examples[0].id}?team=${match.them}` : undefined
  }));
  const fresh = pins.filter(p => !notes.some(n => n.body === p.body && n.source === p.source));
  return <div className="row">
    <button className="btn" disabled={!fresh.length}
            onClick={() => save([...notes, ...fresh])}>{fresh.length ? "Save advice to playbook" : "Advice saved"}</button>
    {failed && <span role="alert">{warning}</span>}
  </div>
}

export function Annotation({fight, ourID, teamID, time}: {
  fight: FightDetail;
  ourID: string;
  teamID: string;
  time: number
}) {
  const them = ourID === fight.blue_id ? fight.red_id : ourID === fight.red_id ? fight.blue_id : teamID;
  const [notes, save, failed] = useBook(ourID, them);
  const [text, edit] = useState("");
  const [saved, done] = useState(false);
  const title = `${fight.blue_name} vs ${fight.red_name} · G${fight.game_no} · ${mmss(time)}`;
  const source = `${fight.date.slice(0, 10)} · ${zoneName(fight.zone)} · ${fight.event}`;

  function add() {
    save([...notes, {
      title,
      body: text.trim(),
      source,
      url: `#/fight/${fight.fight_id}?team=${teamID}&t=${time.toFixed(2)}`
    }]);
    done(true);
    edit("");
  }

  return <div className="annotation">
    <textarea aria-label="Replay note" placeholder="What should the team practice here?" value={text} rows={2}
              maxLength={800} onChange={e => {
      edit(e.target.value);
      done(false)
    }}/>
    <div className="row">
      <button className="btn" disabled={!text.trim()} onClick={add}>Pin at {mmss(time)}</button>
      <a
        href={`#/playbook/${them}`}>{saved && !failed ? "Saved · " : ""}{them === fight.red_id ? fight.red_name : fight.blue_name} playbook
        →</a>
    </div>
    {failed && <span role="alert">{warning}</span>}
  </div>
}

export function Playbook({match, pool}: { match: Match; pool: string[] }) {
  const [notes, save, failed] = useBook(match.us, match.them);
  const [series,saveDraft,draftError] = useDraft(match, pool);
  const [author,identify]=useState("");
  const [packet,review]=useState<Packet>();
  const [rating,rate]=useState("Ready to practice");
  const [status,notify]=useState("");
  const [replace,allowReplace]=useState(false);
  function share(){
    const data:Packet={format:1,us:match.us,them:match.them,author:author.trim(),notes,draft:series};
    const href=URL.createObjectURL(new Blob([JSON.stringify(data)],{type:"application/json"}));
    const link=document.createElement("a");
    link.href=href;
    link.download="team-review.json";
    link.click();
    setTimeout(()=>URL.revokeObjectURL(href),1000);
  }
  async function load(file:File){
    review(undefined);allowReplace(false);notify("");
    if(file.size>1_000_000){notify("Review must be under 1 MB.");return}
    try{
      review(readPacket(await file.text(),match.us,match.them,pool));
    }catch(e){notify(e instanceof SyntaxError?"Invalid JSON file.":String(e))}
  }
  const [text, edit] = useState("");
  const [removed, restore] = useState<Pin>();
  const [exporting,busy]=useState(false);
  const [error,fail]=useState("");
  const [copy,preview]=useState("");
  useEffect(()=>()=>{if(copy) URL.revokeObjectURL(copy)},[copy]);
  useEffect(()=>{preview("")},[notes,series]);
  async function download(){
    busy(true); fail("");
    try {
      const {makeBrief}=await import("../brief");
      const pdf=makeBrief(match,notes,series,location.href,!!match.demo);
      const bytes=await new Promise<Uint8Array>(done=>pdf.getBuffer(done));
      const url=URL.createObjectURL(new Blob([new Uint8Array(bytes)],{type:"application/pdf"}));
      preview(url);
      const a=document.createElement("a");
      a.href=url;
      a.download="match-day-playbook.pdf";
      a.click();
    } catch {fail("PDF export failed. Try Print to save a copy.")}
    finally {busy(false)}
  }
  const hasDraft = series.some(g => g.actions.length);
  return <div className="stack playbook">
    <div className="row"><h2>Match-day playbook</h2><span className="spacer"/>
      <span className="small muted no-print">Stored on this browser</span>
      <button className="btn" onClick={() => window.print()}>Print</button>
      <button className="btn primary" disabled={exporting||(!notes.length&&!hasDraft)} onClick={download}>{exporting?"Preparing…":"Download PDF"}</button>
      {copy&&<a href={copy} target="_blank" rel="noreferrer">Open generated PDF</a>}
      {error&&<span role="alert">{error}</span>}
    </div>
    <details className="card no-print">
      <summary><b>Team review</b> · Exchange drafts, merge notes and record feedback</summary>
      <div className="stack review">
        <div className="muted">{match.demo?"Send an editable copy to a teammate.":"Keep files on authorized local machines. Do not publish licensed reviews."} Import their changes here. Repeated notes are skipped.</div>
        <div className="row">
          <label className="field">Reviewer<input value={author} maxLength={50} onChange={e=>identify(e.target.value)} placeholder="Name or role"/></label>
          <label className="field">Assessment<select value={rating} onChange={e=>rate(e.target.value)}>
            {["Ready to practice","Needs revision","Request evidence"].map(v=><option key={v}>{v}</option>)}
          </select></label>
          <button className="btn" disabled={!author.trim()||!notes.length&&!hasDraft||notes.length>250} onClick={share}>Export review</button>
          <label className="field">Import teammate review<input type="file" accept=".json" onChange={e=>{
            const file=e.target.files?.[0];if(file)void load(file);e.target.value="";
          }}/></label>
        </div>
        {packet && <div className="stack">
          <h2>From {packet.author} · {mergeNotes(notes,packet.notes).length-notes.length} new notes</h2>
          {packet.notes.map((n,i)=><div key={i}><b>{n.title}</b> · {n.body}</div>)}
          <Summary match={match} series={packet.draft}/>
          {packet.draft.some(g=>g.actions.length>0)&&<label><input type="checkbox" checked={replace} onChange={e=>allowReplace(e.target.checked)}/> Replace my draft with this version</label>}
          <div className="row"><button className="btn primary" onClick={()=>{
            save(mergeNotes(notes,packet.notes));if(replace)saveDraft(packet.draft);
            review(undefined);notify(replace?"Notes merged and draft replaced.":"Notes merged. Draft retained.");
          }}>Accept review</button><button className="btn" onClick={()=>review(undefined)}>Cancel</button></div>
        </div>}
        {status&&<div role="status">{status}</div>}
        {draftError&&<div role="alert">{warning}</div>}
      </div>
    </details>
    <div className="card annotation no-print">
      <textarea rows={3} maxLength={1000} placeholder="Write a draft priority, practice goal or shot call…"
                aria-label="Playbook note" value={text} onChange={e => edit(e.target.value)}/>
      <div className="row">
        <button className="btn" disabled={!text.trim()} onClick={() => {
          save([...notes, {title: author.trim()?author.trim()+" · "+rating:"Coach note", body: text.trim()}]);
          edit("")
        }}>{author.trim()?"Add feedback":"Add note"}
        </button>
        {removed && <button className="btn" onClick={() => {
          save([...notes, removed]);
          restore(undefined)
        }}>Undo removal</button>}
        <a href={`#/scout/${match.them}`}>Scout opponent →</a>
        <a href={`#/draft/${match.them}`}>Edit draft →</a></div>
      {failed && <div role="alert">{warning}</div>}
    </div>
    {!notes.length && !hasDraft &&
      <div className="card empty">Save advice, pin a replay moment or start a Fearless draft to build this
        brief.</div>}
    {notes.map((n, i) => <article key={i} className="card">
      <div className="row"><h2>{n.title}</h2><span className="spacer"/>{n.url && <a href={n.url}>▶ Replay</a>}
        <button className="btn" onClick={() => {
          restore(n);
          save(notes.filter((_, j) => j !== i))
        }}>Remove
        </button>
      </div>
      <div className="small muted">{n.source}</div>
      <div className="note-body">{n.body}</div>
    </article>)}
    {hasDraft && <section className="card draft-print"><h2>Fearless draft plan</h2><Summary series={series}
                                                                                            match={match}/>
    </section>}
  </div>
}
