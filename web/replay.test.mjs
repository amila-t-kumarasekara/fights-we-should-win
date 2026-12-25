import test from "node:test";
import assert from "node:assert/strict";
import {replay} from "../training/replay.mjs";
import {emptyGame,turn} from "./src/draft.ts";

function fixture(series,start,index=0){
  const names=Array.from({length:20},(_,n)=>"pick"+(n+index*20));
  const actions=names.map((name,i)=>{
    const t=turn(emptyGame(),i);
    return [t.us?"A":"B",t.ban?"ban":"pick",name];
  });
  const roster=actions.filter(a=>a[1]==="pick").map(([team,,name],i)=>[team,name,String(i%5)]);
  return {series,start,actions,roster,blue:"A",red:"B",winner:"A",number:1};
}
test("the current roster and other series on the same day cannot influence forecasts",()=>{
  const first=fixture("1","2025-01-01",0);
  const second=fixture("2","2025-01-01",1);
  const third=fixture("3","2025-01-02",0);
  const result=replay({data:[first,second,third],begin:"2025-01-01"});
  assert.equal(result.clusters[0].pick.abstain,10);
  assert.equal(result.clusters[1].pick.abstain,10);
  assert.equal(result.clusters[1].outcome.score,Math.log(2));
  assert.ok(result.clusters[2].pick.abstain<10);
  assert.equal(result.clusters[2].pick.n,10);
  const changed=replay({data:[first,second,{...third,roster:[],winner:"B"}],begin:"2025-01-02"});
  assert.deepEqual(changed.clusters[0].pick,result.clusters[2].pick);
});
test("reject illegal repeated picks, incomplete actions and missing prior drafts",()=>{
  const game=fixture("1","2025-02-02");
  const two={...game,number:2};
  const result=replay({begin:"2025-01-01",data:[game,two,{...game,series:"2",actions:[]},{...two,series:"3"}]});
  assert.equal(result.excluded,3);
  assert.equal(result.clusters.length,1);
  assert.equal(result.clusters[0].ban.n,10);
});
