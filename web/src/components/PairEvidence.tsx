import {interval} from "../evidence.ts";
import type {ReactNode} from "react";

type Pair = { name: string; games: number };

export function PairEvidence<T extends Pair>({pairs, total, label, film}: {
  pairs: T[]; total: number; label: string; film?: (pair: T) => ReactNode;
}) {
  const first = pairs[0];
  const tied = pairs.filter(p => p.games === first?.games);
  return <div className="decision">
    <h3>{label}</h3>
    {!first ? <p>No matching games. Broaden the filters.</p> :
      <>
        <h2>{tied.length > 1 ? tied.length + " pairs tied" : first.name}</h2>
        <b>{first.games} of {total} {total === 1 ? "game" : "games"}{tied.length > 1 ? " each" : ""}</b> · {interval(first.games, total)}
        {tied.length > 1 ? <details>
          <summary>Compare all tied pairs</summary>
          {tied.map(p => <div key={p.name}><b>{p.name}</b>{film?.(p)}</div>)}
        </details> : film?.(first)}
      </>}
  </div>
}
