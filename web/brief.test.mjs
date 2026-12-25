import assert from "node:assert/strict";
import {test} from "node:test";
import {makeBrief} from "./src/brief.ts";

test("playbook exports a complete local PDF with working replay targets",async()=>{
  const notes=[{title:"Watch the river",body:"First sweep → reset",source:"Game 1",url:"#/fight/abc?t=22"}];
  const series=[{first:true,blue:false,actions:Array.from({length:20},(_,i)=>"Champion "+i)}];
  const pdf=makeBrief({team:"Home",opponent:"Away"},notes,series,"http://localhost:8081/#/playbook",true);
  const bytes=Buffer.from(await new Promise(done=>pdf.getBuffer(done)));
  assert.equal(bytes.subarray(0,5).toString(),"%PDF-");
  assert.ok(bytes.includes("http://localhost:8081/#/fight/abc?t=22"));
  assert.ok(bytes.includes("%%EOF"));
});
