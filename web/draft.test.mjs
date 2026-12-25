import {test} from "node:test";
import assert from "node:assert/strict";
import {emptyGame, turn, choose, locks, selections, finish, undo, winner, validSeries} from "./src/draft.ts";

const pool = Array.from({length: 65}, (_, i) => "C" + i);

test("first pick independent of map side, both halves of draft", () => {
  const g = emptyGame();
  for (const first of [true, false]) for (const blue of [true, false]) {
    const order = pool.slice(0, 20).map((_, i) => {
      const t = turn({...g, blue, first}, i);
      const side = t.us === first ? "A" : "B";
      return t.ban ? side.toLowerCase() : side;
    });
    assert.equal(order.join(""), "abababABBAABbabaBAAB");
  }
});
test("five games, 40 lockouts, expiring bans and undo", () => {
  let s = [emptyGame()];
  for (let n = 0; n < 5; n++) {
    assert.equal(locks(s).length, n * 10);
    assert.equal(finish(s, "us"), s);
    if (n) {
      const pick = selections(s[n - 1], false, false)[0];
      const ban = selections(s[n - 1], true, true)[0];
      assert.equal(choose(s, pick), s);
      assert.notEqual(choose(s, ban), s);
      assert.equal(undo(s).length, n);
    }
    for (const name of pool) s = choose(s, name);
    const g = s.at(-1);
    assert.equal(g.actions.length, 20);
    for (const us of [true, false]) for (const ban of [true, false]) assert.equal(selections(g, us, ban).length, 5);
    assert.equal(undo(s).at(-1).actions.length, 19);
    s = finish(s, n % 2 ? "them" : "us");
    assert.ok(validSeries(s, pool));
  }
  assert.equal(winner(s), "us");
  assert.equal(winner(undo(s)), undefined);
  assert.equal(finish(s, "them"), s);
});
test("duplicates and corrupt saved drafts", () => {
  const s = choose([emptyGame()], "C1");
  assert.equal(choose(s, "C1"), s);
  assert.equal(validSeries([{...s[0], actions: ["C1", "C1"]}], pool), false);
  assert.equal(validSeries([{...s[0], winner: "them"}], pool), false);
});
