import {readFileSync} from "node:fs";
import {summarize} from "../web/src/study.ts";

const [flag,path,...files]=process.argv.slice(2);
if(flag!=="--verified"||!path)throw Error("Usage: node scripts/study-results.mjs --verified codes.txt study-C*.json");
const codes=new Set(readFileSync(path,"utf8").split(/\s+/).filter(Boolean));
const read=file=>JSON.parse(readFileSync(file,"utf8"));
console.log(JSON.stringify(summarize(files.map(read),codes),null,2));
