import {validSeries,type Series} from "./draft.ts";
import type {Pin} from "./brief.ts";

export type Packet={format:1;us:string;them:string;author:string;notes:Pin[];draft:Series};
export function isPin(p:Pin){
  return !!p && typeof p.title==="string" && p.title.length<=256 &&
    typeof p.body==="string" && p.body.length<=4000 &&
    (p.source===undefined || (typeof p.source==="string" && p.source.length<=500)) &&
    (p.url===undefined || (typeof p.url==="string" && /^#\/fight\/[\w-]+\?team=[\w-]+(?:&t=\d+(?:\.\d+)?)?$/.test(p.url)));
}
export function readPacket(text:string,us:string,them:string,pool:string[]):Packet{
  const p=JSON.parse(text);
  if(p?.format!==1 || p.us!==us || p.them!==them)throw Error("Select the same team and opponent as the sender.");
  if(typeof p.author!=="string" || !p.author.trim() || p.author.length>50 ||
    !Array.isArray(p.notes)||p.notes.length>250|| !p.notes.every(isPin)|| !validSeries(p.draft,pool))
    throw Error("Invalid notes or draft. Check the sender’s data version.");
  return p;
}
export function mergeNotes(local:Pin[],incoming:Pin[]){
  const combined=local.slice();
  for(const p of incoming)if(!combined.some(n=>n.title===p.title && n.body===p.body &&
    n.url===p.url && n.source===p.source))combined.push(p);
  return combined;
}
