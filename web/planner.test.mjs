import test from "node:test";
import assert from "node:assert/strict";
import {assign,complete,composition,estimate} from "./src/planner.ts";
import {finish,emptyGame,locks,validSeries} from "./src/draft.ts";
const generate=()=>({champions:{},games:100,blueWins:51,samples:[0,1]});
function player(field){
  const z=[0,0,0,0,0];
  return {field,team:[z,z],game:[z,z],bans:[0,0],wins:5}
}
test('flex assignment and empty evidence',()=>{
  const pool=generate();
  pool.champions={flex:player([8,2,0,0,0]),top:player([10,0,0,0,0])};
  assert.equal(assign(["flex","top"],pool,0).slots.get("flex"),1);
  const start=[emptyGame()];
  assert.equal(complete(start,generate(),["A","B"]),start);
});
test('five games with no game-specific data retain ten role fits and no repeats',()=>{
  const pool=generate();
  for(let i=0;i<100;i++)pool.champions["p"+i]=player(Array.from({length:5},(_,j)=>j===i%5?100-i:0));
  const names=Object.keys(pool.champions);
  let s=[emptyGame()];
  for(let i=0;i<5;i++){
    s=complete(s,pool,names);
    assert.equal(locks(s).length,i*10);
    assert.equal(s.at(-1).actions.length,20);
    for(const us of [true,false])assert.equal(composition(s.at(-1),us,pool).slots.size,5);
    assert.ok(validSeries(s,names));
    assert.ok(estimate(s.at(-1),pool)>=0 && estimate(s.at(-1),pool)<=1);
    s=finish(s,i%2?"them":"us");
  }
});
