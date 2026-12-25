import test from "node:test";
import assert from "node:assert/strict";
import {classify} from "./src/localCoach.ts";
import {mergeNotes,readPacket} from "./src/handoff.ts";
import {emptyGame} from "./src/draft.ts";
import {interval} from "./src/evidence.ts";
test("review handoff rejects unknown matchups, illegal drafts and unsafe links",()=>{
 const note={title:"Analyst",body:"Check river",url:"#/fight/abc-02?team=Atlas&t=2.00"};
 const packet={format:1,us:"Atlas",them:"Boreal",author:"staff",notes:[note],draft:[emptyGame()]};
 const load=p=>readPacket(JSON.stringify(p),"Atlas","Boreal",[]);
 assert.deepEqual(mergeNotes([note],load(packet).notes),[note]);
 for(const patch of [{us:"Boreal"},{notes:[{...note,url:"https://example.org"}]},{draft:[{...emptyGame(),actions:["A"]}]}])
   assert.throws(()=>load({...packet,...patch}));
});
test("unsupported topics abstain and coach queries use distinct evidence",()=>{
 for(const [q,k] of [["What do they open?","opener"],["Who to ban?","ban"],["How do they set up for first dragon?","route"],["Where do they fight?","fights"],["Why did we lose?","loss"],["Weather?",undefined]])assert.equal(classify(q),k);
});
test("small sample intervals remain wide",()=>{
 assert.equal(interval(3,3),"44–100%");
 assert.equal(interval(1,1),"21–100%");
 assert.equal(interval(0,0),"No observations");
});
