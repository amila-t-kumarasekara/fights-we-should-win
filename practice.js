// Only the static fictional build loads this adapter. All supported matches
// are Atlas vs Boreal in the same season. No private service is contacted.
(() => {
  const load=async path=>{
    const res=await fetch("./league/"+path+".json");
    if(!res.ok)throw Error("Practice data unavailable");
    return res.json();
  };
  const league=load("league");
  let engine;
  async function init(){
    const go=new Go();
    const module=await WebAssembly.instantiate(await (await fetch("./league/engine.wasm")).arrayBuffer(),go.importObject);
    void go.run(module.instance);
  }
  async function handle(path,options){
    const data=await league;
    const url=new URL(path,location.href), key=url.pathname.slice(5);
    const q=Object.fromEntries(url.searchParams.entries());
    if(key.endsWith("/scout")){
      await (engine??=init());
      const result=window.practiceScout(JSON.stringify(data[key]),JSON.stringify({
        Game:Number(q.game||0), Last:Number(q.lastN||10), Side:q.side, Patch:q.patch, Champion:q.champion,
        Status:q.status, Order:q.order, Challenge:q.challenge, Reveal:q.reveal==="true", MeetingsOnly:q.meetings==="true"
      }));
      if(!result)throw Error("Unknown meeting");
      return JSON.parse(result);
    }
    if(key.endsWith("/draft"))return data[key+q.game];
    if(key.endsWith("/report"))return data[key+(q.lastN||10)];
    if(key==="fan/fight"){
      const eligible=data["teams/Atlas/fights"].filter(f=>f.won!==null&&f.p_win>=.25&&f.p_win<=.75);
      return load(eligible[Math.floor(Math.random()*eligible.length)].fight_id);
    }
    if(key.startsWith("fights/")){
      const [,id,action]=key.split("/");
      if(!data["teams/Atlas/fights"].some(f=>f.fight_id===id))throw Error("Fight not found");
      const f=await load(id);
      if(action!=="scenario")return f;
      // Exact logit deltas for the illustrative demo-v1 weights.
      const s=JSON.parse(options.body), v=f.features, red=s.team===f.red_id, side=red?"red":"blue";
      const baseline=red?1-f.p_win_blue:f.p_win_blue;
      const delta=(.4-.004*v.minute)*s.gold_delta/1000+.3*(s.nearby-v["near_"+side])+.2*(s.ultimates-v["ults_"+side]);
      return {baseline,adjusted:1/(1+(1-baseline)/baseline*Math.exp(-delta))};
    }
    if(key.endsWith("/fights"))return data[key].filter(f=>
      (!q.year||q.year==="2026")&&(!q.zone||f.zone===q.zone)&&(!q.tag||f.tags.includes(q.tag))&&
      (!q.opp||q.opp===f.opp_id)&&(!q.shouldWin||f.should_win)&&(!q.maxP||f.p_win<=+q.maxP)&&
      (!q.outcome||f.won===(q.outcome==="won"))).slice(0,Number(q.limit||300));
    if(key.endsWith("/profile")&&q.year&&q.year!=="2026")throw Error("The practice league only covers 2026.");
    if(!Object.hasOwn(data,key))throw Error("Unknown practice request");
    return data[key];
  }
  window.practiceRequest=async(path,options)=>{
    try{return Response.json(await handle(path,options))}
    catch(e){return Response.json({error:e.message},{status:400})}
  };
})();
