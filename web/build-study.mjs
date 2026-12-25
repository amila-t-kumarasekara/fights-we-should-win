import { build } from "vite";
import { mkdir,writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";

const root=fileURLToPath(new URL(".",import.meta.url));
const dir=new URL("../.cache/demo/",import.meta.url);
const {output}=await build({root,configFile:false,esbuild:{jsx:"automatic"},build:{
  write:false,rollupOptions:{input:root+"src/study-entry.tsx",output:{inlineDynamicImports:true}}
}});
const js=output.find(f=>f.type==="chunk").code.replace(/<\/script/gi,"<\\/script");
const css=output.find(f=>f.fileName.endsWith(".css")).source;
await mkdir(dir,{recursive:true});
await writeFile(new URL("Coach-study.html",dir),`<!doctype html><html lang="en"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; form-action 'none'; base-uri 'none'">
<title>Coach study · Fights We Should Win</title><style>main{margin:auto}${css}</style></head>
<body><main id="root"></main><script type="module">${js}</script></body></html>`);
