// Replay one chronological batch at a time. Only revealed actions can be
// consulted inside a game. All team, win and role statistics are from past days.
import {readFileSync} from "node:fs";
import {pathToFileURL} from "node:url";
import {emptyGame, locks, turn} from "../web/src/draft.ts";
import {recommend, estimate} from "../web/src/planner.ts";

const empty = () => [0,0,0,0,0];
const add = (o,k) => {o[k]=(o[k]??0)+1};
function counts(history, blue, red, number){
  const names=new Set(), champions={}, samples=[0,0], teams=[blue,red];
  const totals={pick:{},ban:{}}, recent={pick:{},ban:{}};
  let blueWins=0;
  for(const g of history){
    if(g.winner===g.blue)blueWins++;
    for(const [i,id] of teams.entries())
      if(g.number===number && [g.blue,g.red].includes(id))samples[i]++;
    for(const [id,name,role] of g.roster){
      if(!name || role==null || !(+role>=0 && +role<5))continue;
      const c=champions[name]??={field:empty(),team:[empty(),empty()],game:[empty(),empty()],bans:[0,0],wins:0};
      const i=teams.indexOf(id);
      c.field[role]++;
      if(id===g.winner)c.wins++;
      if(i>=0){
        c.team[i][role]++;
        if(g.number===number)c.game[i][role]++;
      }
    }
  }
  for(const g of history)for(const [id,kind,name] of g.actions){
    if(!name || !Object.hasOwn(totals,kind))continue;
    names.add(name);
    add(totals[kind],name);
    if(kind==="ban" && champions[name] && teams.includes(id))champions[name].bans[teams.indexOf(id)]++;
  }
  for(const g of history.slice(-100))for(const [,kind,name] of g.actions)
    if(name && Object.hasOwn(recent,kind))add(recent[kind],name);
  const pool={champions,samples,games:history.length,blueWins};
  const order=Array.from(names).sort();
  return {pool,order,totals,recent};
}

function baseline(order, taken, scores){
  return order.filter(n=>!taken.has(n) && scores[n]>0).sort((a,b)=>scores[b]-scores[a]).slice(0,4);
}

// Mirror the blind challenge using earlier head-to-head Game 1s only.
// Score both rival directions. Decline ties rather than breaking them by film volume.
function openerAudit(row,history,scores){
  for(const [rival,us] of [[row.blue,row.red],[row.red,row.blue]]){
    const opening=g=>g.actions.filter(([id,kind])=>id===rival && kind==="pick").map(a=>a[2]);
    const eligible=history.filter(g=>g.number===1 && [g.red,g.blue].includes(rival));
    const meetings=eligible.filter(g=>[g.red,g.blue].includes(us)).slice(-3);
    const forecast=games=>{
      const freq=new Map();
      for(const g of games){
        const picks=opening(g);
        if(picks.length!==5)continue;
        const key=picks.slice(0,2).join("|");
        freq.set(key,(freq.get(key)??0)+1);
      }
      const ranked=[...freq].sort((a,b)=>b[1]-a[1]);
      return ranked.length && ranked[0][1]>=2 && ranked[0][1]!==ranked[1]?.[1]?ranked[0][0]:null;
    };
    const answer=opening(row).slice(0,2).join("|");
    const candidate=forecast(meetings);
    const audit=scores.openers??={n:0,called:0,correct:0};
    audit.n++;
    if(candidate){
      audit.called++;
      audit.correct+=Number(candidate===answer);
    }
  }
}

function evaluate(row, prior, history, scores){
  const {number,blue,red,actions,winner}=row;
  if(number!==prior.length+1 || number>5 || actions.length!==20 || ![blue,red].includes(winner))return false;
  const g={...emptyGame(),first:actions[0][0]===blue};
  const series=[...prior,g], taken=new Set(locks(series));
  const legal=new Set(taken);
  for(const [i,[team,kind,name]] of actions.entries()){
    const t=turn(g,i);
    if(!name || legal.has(name) || team!==(t.us?blue:red) || kind!==(t.ban?"ban":"pick"))return false;
    legal.add(name);
  }
  if(number===1)openerAudit(row,history,scores);
  const {pool,order,totals,recent}=counts(history,blue,red,number);
  const updated={...pool,recent};
  for(const [team,kind,name] of actions){
    const original=recommend(series,pool,order);
    const picks=recommend(series,updated,order);
    const pos=picks.findIndex(x=>x.name===name);
    const popular=baseline(order,taken,totals[kind]);
    const last=baseline(order,taken,recent[kind]);
    if(picks.some(p=>taken.has(p.name)))throw Error("Unavailable recommendation");
    const segments=[kind,kind+(number>=3?"Late":"Early"),kind+"G"+number];
    if(team==="47351")segments.push(kind+"Cloud9");
    for(const key of segments){
      const r=scores[key]??={n:0,score:0,popular:0,recent:0,original:0,top1:0,abstain:0};
      r.n++;
      r.score+=Number(pos>=0);
      r.popular+=Number(popular.includes(name));
      r.recent+=Number(last.includes(name));
      r.original+=Number(original.some(x=>x.name===name));
      r.top1+=Number(pos===0);
      r.abstain+=Number(!picks.length);
    }
    g.actions.push(name);
    taken.add(name);
  }
  const y=Number(winner===blue);
  const ll=p=>-Math.log(Math.max(1e-9,y?p:1-p));
  const p=estimate(g,pool), side=(pool.blueWins+1)/(pool.games+2);
  const o=scores.outcome??={n:0,score:0,side:0,brier:0,sideBrier:0};
  o.n++;o.score+=ll(p);o.side+=ll(side);o.brier+=(p-y)**2;o.sideBrier+=(side-y)**2;
  prior.push(g);
  return true;
}

export function replay({data,begin}){
  const days=new Map(),history=[],clusters=[];
  let eligible=0,excluded=0;
  for(const g of data){
    const day=g.start.slice(0,10);
    if(!days.has(day))days.set(day,new Map());
    const groups=days.get(day);
    if(!groups.has(g.series))groups.set(g.series,[]);
    groups.get(g.series).push(g);
  }
  for(const day of [...days.keys()].sort()){
    const series=days.get(day);
    if(day>=begin)for(const games of series.values()){
      eligible++;
      const prior=[],scores={};
      for(const g of games)if(!evaluate(g,prior,history,scores))excluded++;
      if(scores.outcome)clusters.push(scores);
    }
    for(const games of series.values())history.push(...games);
  }
  return {eligible,excluded,clusters};
}
if(import.meta.url===pathToFileURL(process.argv[1]).href)
  process.stdout.write(JSON.stringify(replay(JSON.parse(readFileSync(0,"utf8")))));
