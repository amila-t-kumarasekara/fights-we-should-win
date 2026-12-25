import { test } from "node:test";
import assert from "node:assert/strict";
import {assign, cases, conditions, counts, grade, summarize, validate, version} from "./src/study.ts";

function session(code="C001") {
  return {code, version, role:"Coach", consent:true, usefulness:4,
    attempts:assign(code).map(t=>({...t, interrupted:false, ms:t.mode==="Table"?21000:17000,
      answers:conditions.map(c=>{
        const {pairs,total}=counts(t.club,c);
        return {pair:pairs[0].name, hits:pairs[0].games, total};
      })}))};
}
const verified=new Set(["C001","C002","C003","C004"]);

test("All four assignments balance order and case difficulty",()=>{
  const runs=Array.from(verified,code=>session(code));
  assert.equal(new Set(runs.map(f=>JSON.stringify(f.attempts[0]))).size,4);
  for(const {attempts} of runs){
    assert.notEqual(attempts[0].mode,attempts[1].mode);
    assert.notEqual(attempts[0].club,attempts[1].club);
    for(const a of attempts){
      assert.deepEqual(a.answers.map(r=>[r.hits,r.total]).sort(),[[3,5],[5,7]]);
      assert.ok(cases[a.club].rows.filter(r=>r.status==="Banned").every(r=>!r.name.includes(cases[a.club].target)));
    }
  }
  const report=summarize(runs,verified);
  assert.deepEqual(report.assignments,[1,1,1,1]);
  assert.equal(report.medianSecondsSaved,4);
  assert.equal(report.fasterWithEqualOrBetterScore,4);
});
test("Malformed consent must fail even for a verified code",()=>{
  for(const consent of ["false","true",false,1,null,undefined]){
    assert.throws(()=>summarize([{...session(),consent}],verified),/Invalid study record/);
  }
});
test("Score raw answers, exclude interrupted sessions and refuse duplicate, unassigned or invalid files",()=>{
  const f=session();
  assert.equal(grade(f.attempts[0]),4);
  f.attempts[1].answers[1].hits=2;
  assert.equal(summarize([f],verified).fasterWithEqualOrBetterScore,0);
  assert.equal(summarize([f],new Set()).includedCoaches,0);
  assert.equal(summarize([{...f,role:"Analyst"}],verified).includedCoaches,0);
  assert.throws(()=>summarize([f,f],verified),/Duplicate/);
  f.attempts[0].interrupted=true;
  assert.equal(summarize([f],verified).includedCoaches,0);
  assert.throws(()=>validate({...f,code:"C003"}),/Invalid timed/);
  assert.throws(()=>assign("C000"));
  f.attempts[0].ms=-4;
  assert.throws(()=>validate(f),/Invalid timed/);
});
