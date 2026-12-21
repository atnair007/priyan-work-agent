"use strict";
const get=id=>document.getElementById(id);
const nonce=document.querySelector('meta[name="priyan-session"]').content;
const offline=document.querySelector('meta[name="priyan-mode"]').content==="demo";
let skills=[];
let image="",reviewToken="",requestID="",activeVideo=null,micStream=null,rec=null,audio=null,timer=null;
const note=text=>get("message").textContent=text;
const show=(id,text)=>{const n=get(id);n.hidden=false;n.textContent=text;};
const recipe=()=>({operation:"copy_demo_report",source:"sample-report.txt",destination:get("destination").value.trim()});
async function call(path,data) {
 const r=await fetch(path,{method:"POST",headers:{"X-Priyan-Session":nonce,...(data instanceof FormData?{}:{"Content-Type":"application/json"})},body:data instanceof FormData?data:JSON.stringify(data||{})});
 const result=await r.json();if(!r.ok)throw Error(result.error||"പ്രവർത്തനം നടന്നില്ല.");return result;
}
function on(id,fn){get(id).addEventListener("click",async()=>{try{await fn();}catch(e){note(e.message||"പ്രവർത്തനം നടന്നില്ല.");}});}
function resetReview(){reviewToken="";get("run").disabled=true;get("steps").replaceChildren();}
function clearSelection(){requestID="";get("selectedRequest").textContent="";get("rejectWork").disabled=true;resetReview();}
async function load(fill=false){
 const r=await call("/api/work/state");get("report").textContent=r.example;
 skills=r.skills||[];
 const v=get("skillVersions"),selected=v.value;v.replaceChildren(new Option("തിരഞ്ഞെടുക്കുക",""));
 for(const k of [...skills].reverse()){v.add(new Option(k.label+" · v"+k.revision,skills.indexOf(k).toString()));}
 if(v.querySelector('option[value="'+selected+'"]'))v.value=selected;
 if(fill&&skills.length){const k=skills[skills.length-1];get("skillName").value=k.label;get("destination").value=k.recipe.destination;v.value=(skills.length-1).toString();}
 get("queue").replaceChildren();
 for(const q of r.requests){
  const wrap=document.createElement("div");wrap.className="queued";
  const text=document.createElement("span");text.textContent=q.recipe.destination+" · "+q.status;wrap.append(text);
  if(q.status==="waiting_for_local_approval"){
   const b=document.createElement("button");b.textContent="ജോലി പരിശോധിക്കുക";
   b.onclick=()=>{clearSelection();requestID=q.id;get("destination").value=q.recipe.destination;get("selectedRequest").textContent="API വഴി വന്ന ജോലി: "+q.recipe.destination;get("rejectWork").disabled=false;get("destination").focus();};
   wrap.append(b);
  }get("queue").append(wrap);
 }
}
on("example",async()=>{await load();get("report").hidden=false;note("ഡമ്മി റിപ്പോർട്ട്; സ്വകാര്യ ഡാറ്റ ഇല്ല.");});
on("capture",async()=>{
 if(!navigator.mediaDevices?.getDisplayMedia)throw Error("നിന്റെ ബ്രൗസറിൽ സ്ക്രീൻ പങ്കിടൽ ലഭ്യമല്ല.");
 activeVideo=await navigator.mediaDevices.getDisplayMedia({video:true,audio:false});
 const feed=get("feed");feed.srcObject=activeVideo;
 try{
  await feed.play(); const drawing=get("frame");
  if(!feed.videoWidth||!feed.videoHeight)throw Error("സ്ക്രീൻ ഫ്രെയിം കിട്ടിയില്ല.");
  const ratio=Math.min(1,1120/feed.videoWidth,920/feed.videoHeight);drawing.width=Math.round(feed.videoWidth*ratio);drawing.height=Math.round(feed.videoHeight*ratio);
  drawing.getContext("2d").drawImage(feed,0,0,drawing.width,drawing.height);image=drawing.toDataURL("image/jpeg",.70);
  drawing.hidden=false;note("സ്ക്രീൻ ഫ്രെയിം ഇവിടെ മാത്രം. പങ്കിടൽ നിർത്തി.");
 }finally{activeVideo.getTracks().forEach(x=>x.stop());activeVideo=null;feed.srcObject=null;}
});
on("clearFrame",()=>{image="";const c=get("frame");c.getContext("2d").clearRect(0,0,c.width,c.height);c.hidden=true;note("ഫ്രെയിം ഒഴിവാക്കി.");});
function haveAudio(){get("transcribeWork").disabled=!audio;get("discardWorkAudio").disabled=!audio;}
on("recordWork",async()=>{
 if(!navigator.mediaDevices?.getUserMedia||!window.MediaRecorder)throw Error("മൈക്ക് ലഭ്യമല്ല. ഘട്ടങ്ങൾ ടൈപ്പ് ചെയ്യാം.");
 micStream=await navigator.mediaDevices.getUserMedia({audio:true,video:false});
 try {rec=new MediaRecorder(micStream);}catch(e){micStream.getTracks().forEach(t=>t.stop());micStream=null;throw e;}
 const chunks=[];rec.ondataavailable=e=>{if(e.data.size)chunks.push(e.data);};
 rec.onstop=()=>{clearTimeout(timer);micStream.getTracks().forEach(x=>x.stop());micStream=null;
  audio=new Blob(chunks,{type:rec.mimeType});if(!audio.size)audio=null;haveAudio();get("recordWork").disabled=false;get("stopWork").disabled=true;note("റെക്കോർഡിങ് നിർത്തി. ഇതുവരെ അയച്ചിട്ടില്ല.");};
 audio=null;haveAudio();rec.start();timer=setTimeout(()=>{if(rec.state==="recording")rec.stop();},30000);
 get("recordWork").disabled=true;get("stopWork").disabled=false;note("റെക്കോർഡ് ചെയ്യുന്നു (പരമാവധി 30 സെക്കൻഡ്).");
});
on("stopWork",()=>{if(rec?.state==="recording")rec.stop();});
on("discardWorkAudio",()=>{audio=null;haveAudio();note("റെക്കോർഡിങ് ഒഴിവാക്കി.");});
on("transcribeWork",async()=>{
 if(!audio)return;
 if(!offline&&(!get("synthetic").checked||!confirm("ഈ ഡമ്മി റെക്കോർഡിങ് എഴുത്താക്കാൻ OpenAI-ലേക്ക് അയയ്ക്കട്ടേ?")))return note("ഒന്നും അയച്ചിട്ടില്ല.");
 const form=new FormData();form.append("file",audio,audio.type.includes("ogg")?"demo.ogg":audio.type.includes("mp4")?"demo.mp4":"demo.webm");form.append("key",get("workflowKey").value);
 const r=await call("/api/transcribe",form);get("narration").value=r.text;audio=null;haveAudio();note("എഴുത്ത് കിട്ടി. വേണമെങ്കിൽ തിരുത്തിയിട്ട് രൂപരേഖ നോക്കാം.");
});
async function plan(ai){
 const text=get("narration").value.trim();
 const provider=get("workflowProvider").value;
 const who={openai:"OpenAI",gemini:"Gemini",ollama:"ഈ പി.സിയിലെ Ollama"}[provider];
 const summary=provider==="openai"&&image?"ഡമ്മി എഴുത്തും കാണുന്ന ഒറ്റ ഫ്രെയിമും":"ഡമ്മി എഴുത്ത് മാത്രം";
 if(ai&&!offline&&(!get("synthetic").checked||!confirm(summary+" "+who+"-ന് നൽകട്ടേ?")))return note("ഒന്നും അയച്ചിട്ടില്ല.");
 const p={narration:text,send:ai,synthetic:get("synthetic").checked};
 if(ai){
  p.provider=provider;
  if(provider==="openai"){p.image=image;p.openai=get("workflowKey").value;p.model=get("workflowModel").value;}
  else if(provider==="gemini"){p.gemini=get("geminiKey").value;p.model=get("geminiModel").value;}
  else{p.model=get("ollamaModel").value;}
 }
 const r=await call("/api/work/plan",p);clearSelection();get("destination").value=r.recipe.destination;note(r.info);
}
on("planLocal",()=>plan(false));on("planAI",()=>plan(true));
get("destination").addEventListener("input",()=>{if(requestID)clearSelection();else resetReview();});
get("skillVersions").addEventListener("change",()=>{
 const k=skills[Number(get("skillVersions").value)];if(get("skillVersions").value!==""&&k){clearSelection();get("skillName").value=k.label;get("destination").value=k.recipe.destination;note("v"+k.revision+" തുറന്നു. ഫയലൊന്നും മാറ്റിയിട്ടില്ല.");}
});
get("skillImport").addEventListener("change",async()=>{
 const f=get("skillImport").files[0];if(!f)return;
 try{
  if(f.size>8192)throw Error("ചെറിയ ഡമ്മി സ്കിൽ JSON മാത്രമേ എടുക്കൂ.");
  const x=JSON.parse(await f.text()),r=x?.recipe;
  if(x?.format!=="priyan-work-skill-v1"||Object.keys(x).length!==3||typeof x.name!=="string"||!x.name.trim()||[...x.name].length>60||
     !r||Object.keys(r).length!==3||r.operation!=="copy_demo_report"||r.source!=="sample-report.txt"||
     typeof r.destination!=="string"||!/^report-[a-z0-9][a-z0-9_-]{0,40}\.txt$/i.test(r.destination))throw Error("ഈ ഫയൽ പരിധി നിശ്ചയിച്ച ഡമ്മി സ്കിൽ അല്ല.");
  clearSelection();get("skillName").value=x.name;get("destination").value=r.destination;
  note("ഡമ്മി സ്കിൽ പ്രിവ്യൂവിൽ തുറന്നു. സേവ് ചെയ്തിട്ടില്ല; ഒന്നും ഓടിച്ചിട്ടുമില്ല.");
 }catch(e){note(e.message||"സ്കിൽ വായിക്കാനായില്ല.");}finally{get("skillImport").value="";}
});
on("saveWork",async()=>{
 await load();
 const label=get("skillName").value.trim();
 const old=skills.filter(x=>x.label.toLowerCase()===label.toLowerCase()).sort((a,b)=>b.revision-a.revision)[0];
 if(old&&!confirm(label+" · v"+old.revision+" → v"+(old.revision+1)+"\nപഴയ ലക്ഷ്യം: "+old.recipe.destination+"\nപുതിയ ലക്ഷ്യം: "+recipe().destination+"\nപുതിയ പതിപ്പ് സേവ് ചെയ്യട്ടേ?"))return;
 const k=await call("/api/work/save",{recipe:recipe(),label,base_revision:old?old.revision:0,approved:!!old});
 await load();
 note(k.label+" · v"+k.revision+" സേവ് ചെയ്തു. ഡമ്മി ഫയൽ ഒന്നും മാറ്റിയിട്ടില്ല.");
});
on("review",async()=>{
 const r=await call("/api/work/dry-run",{recipe:recipe(),request_id:requestID});
 resetReview();reviewToken=r.token;for(const s of r.steps){const li=document.createElement("li");li.textContent=s;get("steps").append(li);}get("run").disabled=false;
 note("പ്രിവ്യൂ മാത്രം. ഇതുവരെ ഫയൽ ഒന്നും എഴുതിയിട്ടില്ല.");
});
on("run",async()=>{
 if(!reviewToken||!confirm("ഈ ഡമ്മി റിപ്പോർട്ടിന്റെ കോപ്പി ഇപ്പോൾ ഉണ്ടാക്കട്ടേ?"))return;
 const p={recipe:recipe(),token:reviewToken,approved:true,request_id:requestID};
 get("run").disabled=true;reviewToken="";
 const r=await call("/api/work/run",p);
 show("result","കോപ്പി പരിശോധിച്ചു: "+r.file+"\nഒറിജിനൽ മാറ്റിയിട്ടില്ല.\nഡമ്മി ഫോൾഡർ: "+r.folder);
 clearSelection();await load();note("ഡമ്മി ജോലി പൂർത്തിയായി.");
});
on("rejectWork",async()=>{if(requestID){await call("/api/work/reject",{request_id:requestID,approved:true});clearSelection();await load();note("ക്യൂ ജോലി നിരസിച്ചു.");}});
on("enableBridge",async()=>{
 if(!confirm("ഈ പി.സിയിൽ മാത്രം ഉപയോഗിക്കാവുന്ന API ടോക്കൺ തുറക്കട്ടേ?"))return;
 const r=await call("/api/work/bridge-enable",{approved:true});
 show("bridgeInfo",r.endpoint+"\nAuthorization: Bearer "+r.token+"\nടോക്കൺ ചാറ്റിൽ അയയ്ക്കരുത്. ആപ്പ് അടച്ചാൽ ഇത് അസാധുവാകും.");
});
on("disableBridge",async()=>{await call("/api/work/bridge-disable");get("bridgeInfo").hidden=true;get("bridgeInfo").textContent="";note("API ടോക്കൺ പിൻവലിച്ചു.");});
on("refreshWork",()=>load());load(true).catch(e=>note(e.message));
window.addEventListener("pagehide",()=>{activeVideo?.getTracks().forEach(t=>t.stop());micStream?.getTracks().forEach(t=>t.stop());});
