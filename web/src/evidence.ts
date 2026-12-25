// Wilson score interval for a proportion. Never substitute zero for missing games.
export function interval(hits:number,n:number){
  if(!n)return "No observations";
  const z=1.96,p=hits/n, center=p+z*z/(2*n), radius=z*Math.sqrt(p*(1-p)/n+z*z/(4*n*n));
  const bound=(v:number)=>Math.round(100*v/(1+z*z/n));
  return `${bound(center-radius)}–${bound(center+radius)}%`;
}
