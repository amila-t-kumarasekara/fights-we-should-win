import pdfMake from "pdfmake/build/pdfmake.js";
import fonts from "pdfmake/build/vfs_fonts.js";
import {selections, type Series} from "./draft.ts";
import type {Match} from "./pages/Prep";

pdfMake.addVirtualFileSystem(fonts);
export type Pin = {title:string;body:string;url?:string;source?:string};

export function makeBrief(match:Match,notes:Pin[],series:Series,base:string,demo:boolean) {
  const blue="#1747bc", ink="#15243b",gray="#566579";
  const title=match.team+" vs "+match.opponent;
  const content:object[]=[
    {text:"FIGHTS WE SHOULD WIN    /    MATCH-DAY PLAYBOOK",color:blue,fontSize:10,bold:true,characterSpacing:1},
    {text:title,fontSize:24,bold:true,margin:[0,7,0,15]},
  ];
  const label=(text:string)=>({text,color:gray,fontSize:9,margin:[0,2,0,4]});
  const section=(text:string)=>({text,bold:true,fontSize:14,margin:[0,4,0,6],color:blue});
  for(const [i,n] of notes.entries()){
    const heading={text:`${String(i+1).padStart(2,"0")}   ${n.title}`,fontSize:12,bold:true};
    const stack:object[]=[heading];
    if(n.source)stack.push(label(n.source));
    stack.push({text:n.body.replaceAll(" → "," then "),margin:[0,4,0,0]});
    if(n.url?.startsWith("#/fight/"))stack.push({text:"Open replay",color:blue,link:new URL(n.url,base).href,fontSize:9,margin:[0,5,0,0]});
    content.push({stack,unbreakable:n.body.length<700 && n.body.split("\n").length<12,margin:[0,0,0,14]});
  }
  const planned=series.filter(g=>g.actions.length);
  for(const [i,g] of planned.entries()){
    const rows=[true,false].map(us=>[
      {text:us?match.team:match.opponent,bold:true,color:us===g.blue?blue:"#a12542"},
      selections(g,us,false).join(", ")||"—",selections(g,us,true).join(", ")||"—"
    ]);
    const header=["Team","Picks","Bans"].map(text=>({text,bold:true,fillColor:"#e9effc"}));
    const first=g.first?match.team:match.opponent;
    content.push({unbreakable:true,margin:[0,0,0,12],stack:[
      ...(i===0?[section("Fearless draft plan")]:[]),
      {text:`Game ${i+1}    /    ${first} first pick    ·    ${g.blue?match.team:match.opponent} blue side`,bold:true,margin:[0,0,0,5]},
      {table:{widths:["24%","38%","38%"],body:[header,...rows]},layout:"lightHorizontalLines",fontSize:9}
    ]});
  }
  return pdfMake.createPdf({
    info:{title},pageSize:"A4",pageMargins:[40,46,40,48],
    defaultStyle:{fontSize:10,lineHeight:1.2,color:ink},
    header:(page:number)=>page===1?null:{text:title+"   /   Match-day playbook",color:blue,fontSize:10,bold:true,margin:[40,18,40,0]},
    footer:(page:number,total:number)=>({margin:[42,10],columns:[
      label(demo?"Practice only · Fictional data":"Match data provided by GRID · Internal coaching review"),
      {...label(`${page} / ${total}`),alignment:"right",width:68}
    ]}),content
  });
}
