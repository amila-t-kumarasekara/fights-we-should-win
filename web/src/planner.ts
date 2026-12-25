import {choose, locks, selections, turn, type Game, type Series} from "./draft.ts";

export const lanes = ["Top", "Jungle", "Mid", "Bot", "Support"];
type Usage = {field:number[]; team:number[][]; game:number[][]; bans:number[]; wins:number};
export type Pool = {recent?:Record<"pick"|"ban",Record<string,number>>; champions:Record<string,Usage>; samples:number[]; games:number; blueWins:number};
type Assignment = {score:number; slots:Map<string,number>};
const sum=(a:number[])=>a.reduce((v,n)=>v+n,0);

// Try all feasible flex assignments (at most 5! complete matchings).
// A role must have been observed and comprise at least 20% of this champion's starts.
export function assign(names:string[], pool:Pool, side:number) {
  let best:Assignment={score:0,slots:new Map()};
  const slots=new Map<string,number>();
  function visit(i:number, used:number, score:number){
    if(i===names.length){
      if(slots.size>best.slots.size || (slots.size===best.slots.size && score>best.score))
        best={score,slots:new Map(slots)};
      return;
    }
    const name=names[i], c=pool.champions[name];
    if(c) c.field.forEach((n,role)=>{
      if(!n || n*5<sum(c.field) || (used & (1<<role)))return;
      slots.set(name,role);
      const weight=Math.log1p(n)+2*Math.log1p(c.team[side][role])+Math.log1p(c.game[side][role]);
      visit(i+1,used|(1<<role),score+weight);
      slots.delete(name);
    });
    if(slots.size+names.length-i-1>=best.slots.size)visit(i+1,used,score);
  }
  visit(0,0,0);
  return best;
}

// A denial must not consume the last viable pick for either lineup.
// Match both sets of vacancies against distinct candidates (flexes included).
function canFinish(roles:number[], available:string[], pool:Pool){
  const matched=new Map<string,number>();
  function claim(role:number,seen:Set<string>):boolean{
    for(const name of available){
      const counts=pool.champions[name]?.field;
      if(!counts || !counts[role] || counts[role]*5<sum(counts) || seen.has(name))continue;
      seen.add(name);
      const other=matched.get(name);
      if(other===undefined || claim(other,seen)){
        matched.set(name,role);
        return true;
      }
    }
    return false;
  }
  return roles.every(role=>claim(role,new Set()));
}

export function recommend(series:Series,pool:Pool,names:string[]){
  const g=series.at(-1)!, t=turn(g);
  if(!t)return [];
  const side=t.us?0:1, target=t.ban?1-side:side;
  const picks=selections(g,t.ban?!t.us:t.us,false);
  const base=assign(picks,pool,target);
  const taken=new Set([...locks(series),...g.actions]);
  const other=composition(g,target!==0,pool).missing;
  const available=names.filter(n=>!taken.has(n));
  const ranked=available.flatMap(name=>{
    const c=pool.champions[name];
    if(!c)return [];
    const fit=assign([...picks,name],pool,target);
    const role=fit.slots.get(name);
    if(role===undefined || fit.slots.size<=base.slots.size)return [];
    const team=c.team[target][role], same=c.game[target][role], field=c.field[role];
    const history=fit.score-base.score+(t.ban?Math.log1p(c.bans[side]):0);
    const count=pool.recent?.[t.ban?"ban":"pick"][name]??0;
    const score=history+4*Math.log1p(count);
    return [{name,role,score,team,same,field,count,source:same?"Same game number":team?"Team pool":"Wider field"}];
  }).sort((a,b)=>b.score-a.score || b.field-a.field);
  const feasible=[];
  for(const p of ranked){
    const used=[...(t.ban?base:assign([...picks,p.name],pool,target)).slots.values()];
    const needs=[...other.map(l=>lanes.indexOf(l)),...lanes.map((_,i)=>i).filter(i=>!used.includes(i))];
    if(canFinish(needs,available.filter(n=>n!==p.name),pool))feasible.push(p);
    if(feasible.length===4)break;
  }
  return feasible;
}

export function complete(s:Series,pool:Pool,names:string[]){
  let next=s;
  while(turn(next.at(-1)!)){
    const pick=recommend(next,pool,names)[0];
    if(!pick)break; // leave an unresolved step to the coach
    const changed=choose(next,pick.name);
    if(changed===next)break;
    next=changed;
  }
  return next;
}

export function composition(g:Game,us:boolean,pool:Pool){
  const picks=selections(g,us,false), side=us?0:1;
  const fit=assign(picks,pool,side);
  const missing=lanes.filter((_,i)=>![...fit.slots.values()].includes(i));
  const unplaced=picks.filter(n=>!fit.slots.has(n));
  const unfamiliar=picks.filter(n=>{
    const role=fit.slots.get(n);
    return role!==undefined && pool.champions[n].team[side][role]<3;
  });
  return {slots:fit.slots,missing,unplaced,unfamiliar};
}

// Smoothed champion win associations. Partial lineups shrink to side prior.
// Treat this as a directional baseline, never as the effect of a ban.
export function estimate(g:Game,pool:Pool){
  const prior=(pool.blueWins+1)/(pool.games+2);
  function lift(us:boolean){
    return selections(g,us,false).reduce((total,n)=>{
      const c=pool.champions[n];
      return total+(c?(c.wins-sum(c.field)/2)/(sum(c.field)+50):0);
    },0)/5;
  }
  return Math.max(0,Math.min(1,(g.blue?prior:1-prior)+lift(true)-lift(false)));
}
