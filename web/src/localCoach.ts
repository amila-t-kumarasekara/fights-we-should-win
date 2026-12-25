import {api, champions, scouting, zoneName, type AgentAnswer, type Example} from "./api.ts";
import {interval} from "./evidence.ts";

// Small on-device multinomial Naive Bayes classifier. The model chooses
// a query, never generates statistics or replay identifiers.
const corpus={
  opener:"draft opening openings opener open openers picks pick priority champions first two duo pair start scout predict",
  ban:"ban bans banned remove deny backup substitute counter response alternative alternatives",
  route:"path paths jungle pathing jungler rotation route early routes start setup objective dragon drake pathing jungle",
  fights:"where fight fights fight fighting engagements teamfights zone zones location river baron pit dragon",
  loss:"lost lose losses losing why mistakes review threw throw lead ahead favored should win late arrival"
};
const tokens=(s:string)=>s.toLowerCase().match(/[a-z]+/g)??[];
const vocab=new Set(tokens(Object.values(corpus).join(" ")));
export function classify(q:string){
  const terms=tokens(q.replace(/set up|first (dragon|drake)/gi,"setup")).filter(w=>vocab.has(w));
  if(!terms.length)return;
  return Object.entries(corpus).map(([label,text])=>{
    const words=tokens(text);
    return {label,score:terms.reduce((s,w)=>s+Math.log((1+words.filter(x=>x===w).length)/(words.length+vocab.size)),0)};
  }).sort((a,b)=>b.score-a.score)[0].label;
}
export async function answer(question:string,us:string,them:string,opponent:string):Promise<AgentAnswer>{
  const intent=classify(question);
  const game=Number(question.match(/\bg(?:ame)?\s*([1-5])\b/i)?.[1]??1);
  const start=performance.now();
  const result=(text:string,examples:Pick<Example,"id">[]=[],summary="")=>{
    const citations=examples.slice(0,3).map(e=>e.id);
    return {text:[text,...citations.map(id=>`[fight:${id}]`)].join(" "),citations,
      model:"Local intent classifier",tool_calls:summary?[{name:intent==="loss"?"fight review":"draft intelligence",input:{us,them,game},ok:true,summary,ms:Math.round(performance.now()-start)}]:[]};
  };
  if(!intent)return result("I can check opening pairs, bans, jungle routes, fight zones and favored losses. Try asking about Game 1.");
  if(intent==="loss"){
    const zone=/baron/i.test(question)?"baron_pit":/dragon|drake/i.test(question)?"dragon_pit":undefined;
    const rows=await api.fights(us,{lastN:10,shouldWin:true,zone,limit:300});
    const counts=new Map<string,number>();
    rows.forEach(f=>f.tags?.forEach(t=>counts.set(t,(counts.get(t)??0)+1)));
    const tag=[...counts].sort((a,b)=>b[1]-a[1])[0];
    return result(`Our last ten series · ${rows.length} favored losses${zone?" in "+zoneName(zone):""}. `+
      (tag?`Most frequent review signal: **${zoneName(tag[0])}** in ${tag[1]}. Check the opening positions.`:"No recurring tag found."),
      rows.filter(f=>!tag||f.tags?.includes(tag[0])).map(f=>({id:f.fight_id})), "Our last 10 series");
  }
  const r=await scouting(them,{vs:us,game,lastN:10,h2h:true});
  const scope=`${opponent} · head-to-head G${game} · ${r.games} games`;
  if(!r.games)return result("No matching games in the last ten meetings. Try a different game number.",[],scope);
  const warn=r.games<5?" Small sample. Treat this as a practice hypothesis.":"";
  if(intent==="route"){
    const rows=(r.rotations??[]).filter(x=>x.nearby!==null);
    const count=rows.filter(x=>x.nearby!>=3).length;
    const zone=r.zones.find(p=>p.name==="dragon_pit");
    return result((rows.length?`${opponent} had three or more players near dragon 30 seconds before the first take in **${count} of ${rows.length}** setups. Rehearse a river entrance before committing.`:"No first dragon samples.")+warn+(zone?" Related pit fights:":""),zone?.examples,scope);
  }
  if(intent==="fights"){
    const desired=/baron/i.test(question)?"baron_pit":/dragon|drake/i.test(question)?"dragon_pit":/river/i.test(question)?"river":null;
    const p=desired?r.zones.find(z=>z.name===desired):r.zones[0];
    return p?result(`${opponent} fought in **${zoneName(p.name)}** in ${p.games} of ${r.games} games. Fight record · ${p.wins} won, ${p.losses} lost, ${p.even} even.${warn}`,p.examples,scope):result("No fights in this zone.",[],scope);
  }
  const clean=(s:string)=>" "+tokens(s).join(" ")+" ";
  const champ=intent==="ban"?(await champions()).sort((a,b)=>b.length-a.length).find(name=>clean(question).includes(clean(name))):undefined;
  if(intent==="ban" && champ){
    const alt=await scouting(them,{vs:us,game,lastN:10,h2h:true,champion:champ,status:"banned"});
    const p=alt.openers[0];
    const tied=alt.openers.filter(item=>item.games===p?.games);
    if(tied.length>1)return result(`With ${champ} banned, ${tied.length} opening pairs tied at ${p.games} of ${alt.games} games each. No clear fallback. Compare ${tied.slice(0,3).map(x=>x.name).join(" · ")}. Full sample covers the last ten meetings.`,
      tied.flatMap(x=>x.examples.slice(0,1)),scope);
    return p?result(`With ${champ} banned against them, ${opponent} opened **${p.name}** in ${p.games} of ${alt.games} games. Rehearse that alternative. This cannot establish the value of a ban.`,p.examples,scope):result(`No matching bans against ${opponent} for ${champ}.`,[],scope);
  }
  const a=r.advice[intent==="ban"?1:0], opener=r.openers[0];
  return a?result(`**${a.title}** · ${a.evidence} ${a.action}`+(intent==="opener"&&opener?` Opening frequency interval (95%) · ${interval(opener.games,r.games)}.`:"")+warn,a.examples,scope):result("No supported recommendation.",[],scope);
}
