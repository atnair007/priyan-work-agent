'use strict';
const by=id=>document.getElementById(id);
const session=document.querySelector('meta[name=session]').content;
const demo=document.querySelector('meta[name=mode]').content==='demo';
by('mode').textContent=demo?'ഓഫ്‌ലൈൻ പരീക്ഷണം · ചെലവില്ല':'LOCAL APP · LIVE APIs';
let profiles=[],selected=-1,history=[],last='',busy=false,voiceBusy=false,available=[],audioURL='',rec=null,chunks=[],recording=null,recordStream=null,stopTimer=0;
const maxFile=15*1024*1024;
function status(msg,err=false,voice=false){const el=by(voice?'voiceStatus':'status');el.textContent=msg;el.classList.toggle('error',err)}
async function request(path,data,isForm=false){
 const headers={'X-Priyan-Session':session};
 const opt={method:data===undefined?'GET':'POST',headers,cache:'no-store',credentials:'same-origin'};
 if(data!==undefined){if(isForm) opt.body=data;else{headers['Content-Type']='application/json';opt.body=JSON.stringify(data)}}
 const res=await fetch(path,opt);
 if(!res.ok){const obj=await res.json().catch(()=>({}));throw Error(obj.error||'Request could not be completed.')}
 return res;
}
function setBusy(v){busy=v;for(const k of ['ask','clear'])by(k).disabled=v;by('speak').disabled=v||!last;by('record').disabled=v;by('transcribe').disabled=v||!recording;by('discard').disabled=v||!recording}
function blockVoice(v){voiceBusy=v;for(const k of ['save','new','clone','voices','listVoices','availableVoices'])by(k).disabled=v;by('remove').disabled=v||selected<0}
function refreshSlots(pick){
 const s=by('voices');s.replaceChildren();const empty=document.createElement('option');empty.textContent='— ശബ്ദം തിരഞ്ഞെടുക്കുക —';empty.value='-1';s.add(empty);
 for(let i=0;i<profiles.length;i++){const o=document.createElement('option');o.value=i;o.textContent=profiles[i].label;s.add(o)}
 s.value=pick>=0&&pick<profiles.length?String(pick):'-1';selectSlot(Number(s.value));by('count').textContent=profiles.length+' / 10';
}
function selectSlot(i){selected=i;const p=profiles[i];by('label').value=p?.label||'';by('voiceid').value=p?.voice||'';by('remove').disabled=i<0||voiceBusy}
async function saveSlots(list,i){profiles=await (await request('/api/profiles',list)).json();refreshSlots(i)}
by('voices').addEventListener('change',()=>selectSlot(Number(by('voices').value)));
by('new').addEventListener('click',()=>{by('voices').value='-1';selectSlot(-1);by('label').focus()});
by('save').addEventListener('click',async()=>{
 const label=by('label').value.trim(),voice=by('voiceid').value.trim();
 const i=selected<0?profiles.length:selected;
 if(i>=10){status('പത്ത് സ്ലോട്ടും നിറഞ്ഞു. ഒന്നിനെ തിരഞ്ഞെടുക്കുകയോ നീക്കുകയോ ചെയ്യൂ.',true,true);return}
 const list=profiles.slice();list[i]={label,voice};
 blockVoice(true);try{await saveSlots(list,i);status('ഈ പി.സിയിൽ സേവ് ചെയ്തു.',false,true)}catch(e){status(e.message,true,true)}finally{blockVoice(false)}
});
by('remove').addEventListener('click',async()=>{
 if(selected<0||!confirm('ഈ പി.സിയിലെ സ്ലോട്ട് മാത്രം നീക്കണോ?'))return;
 blockVoice(true);try{await saveSlots(profiles.filter((_,i)=>i!==selected),-1);status('പ്രാദേശിക സ്ലോട്ട് നീക്കി.',false,true)}catch(e){status(e.message,true,true)}finally{blockVoice(false)}
});
function display(role,text){
 const outer=document.createElement('div');outer.className='turn '+role;
 const name=document.createElement('strong');name.textContent=role==='user'?'അഭി':'AI മറുപടി';
 outer.append(name,document.createTextNode(text));const output=by('history');output.append(outer);output.scrollTop=output.scrollHeight;
}
by('ask').addEventListener('click',async()=>{
 if(busy||rec)return;
 const question=by('question').value.trim();
 if(!question){status('ഒരു ചോദ്യം എഴുതൂ.',true);return}
 setBusy(true);status(demo?'ഓഫ്‌ലൈൻ പരീക്ഷണം…':'മറുപടിക്കായി OpenAI-ലേക്ക് അയയ്ക്കുന്നു…');
 try{const j=await (await request('/api/ask',{text:question,history:history.slice(-12),openai:by('okey').value.trim(),model:by('model').value.trim()})).json();
 history.push({role:'user',content:question},{role:'assistant',content:j.text});history=history.slice(-12);
 display('user',question);display('assistant',j.text);last=j.text;by('question').value='';status('മറുപടി തയ്യാറായി. കേൾക്കാൻ വായിക്കുക അമർത്തൂ.');
 }catch(e){status(e.message,true)}finally{setBusy(false)}
});
function clearAudio(){const a=by('player');a.pause();a.removeAttribute('src');a.load();a.hidden=true;if(audioURL)URL.revokeObjectURL(audioURL);audioURL='';by('stop').disabled=true}
by('speak').addEventListener('click',async()=>{
 if(busy||rec||!last)return;
 const voice=profiles[selected]?.voice||by('voiceid').value.trim();if(!voice){status('ElevenLabs Voice ID നൽകുകയോ സ്ലോട്ട് തിരഞ്ഞെടുക്കുകയോ ചെയ്യൂ.',true);return}
 clearAudio();setBusy(true);status(demo?'ഓഫ്‌ലൈൻ പരീക്ഷണ ശബ്ദം ഒരുക്കുന്നു…':'മറുപടി മാത്രം ElevenLabs-ലേക്ക് അയയ്ക്കുന്നു…');
 try{const res=await request('/api/speak',{text:last,voice,tts:by('tts').value,eleven:by('ekey').value.trim()});
 audioURL=URL.createObjectURL(await res.blob());const a=by('player');a.src=audioURL;a.hidden=false;by('stop').disabled=false;
 await a.play().catch(()=>{});status(demo?'ഇത് ഒരു ടെസ്റ്റ് ടോൺ മാത്രമാണ്.':'AI ശബ്ദം തയ്യാറായി. ഓഡിയോ പ്ലെയറിൽ വീണ്ടും കേൾക്കാം.');
 }catch(e){status(e.message,true)}finally{setBusy(false)}
});
by('stop').addEventListener('click',()=>by('player').pause());
by('clear').addEventListener('click',()=>{history=[];last='';by('history').replaceChildren();clearAudio();by('question').value='';setBusy(false);status('ഈ സെഷനിലെ ചാറ്റ് മായ്ച്ചു.')});
function setRecording(b){recording=b;by('transcribe').disabled=!b;by('discard').disabled=!b}
function stopMic(){if(rec&&rec.state==='recording')rec.stop();clearTimeout(stopTimer)}
by('record').addEventListener('click',async()=>{
 if(busy)return;
 if(rec){stopMic();return}
 if(!navigator.mediaDevices?.getUserMedia||!window.MediaRecorder){status('ഈ ബ്രൗസറിൽ മൈക്ക് ലഭ്യമല്ല. Edge/Chrome ഉപയോഗിക്കുകയോ ടൈപ്പ് ചെയ്യുകയോ ചെയ്യൂ.',true);return}
 by('record').disabled=true;
 try{
  recordStream=await navigator.mediaDevices.getUserMedia({audio:true});clearAudio();setRecording(null);chunks=[];
  const preferred=['audio/webm;codecs=opus','audio/mp4','audio/ogg;codecs=opus'].find(t=>MediaRecorder.isTypeSupported(t));
  rec=preferred?new MediaRecorder(recordStream,{mimeType:preferred}):new MediaRecorder(recordStream);
  rec.ondataavailable=e=>{if(e.data.size)chunks.push(e.data)};
  rec.onstop=()=>{const blob=new Blob(chunks,{type:rec.mimeType||'audio/webm'});recordStream.getTracks().forEach(t=>t.stop());rec=null;recordStream=null;chunks=[];by('record').textContent='🎙 റെക്കോർഡ്';by('ask').disabled=false;by('speak').disabled=!last;
   if(blob.size>maxFile||!blob.size){setRecording(null);status('റെക്കോർഡിങ് ലഭിച്ചില്ല അല്ലെങ്കിൽ വലുപ്പം കൂടുതലാണ്.',true)}else{setRecording(blob);status('റെക്കോർഡിങ് ഈ ടാബിൽ മാത്രം. അയയ്ക്കുന്നതിന് “എഴുത്താക്കുക” അമർത്തൂ.')}
  };
  rec.start();by('record').textContent='■ റെക്കോർഡ് നിർത്തുക';by('ask').disabled=true;by('speak').disabled=true;
  stopTimer=setTimeout(stopMic,30000);status('മൈക്ക് റെക്കോർഡ് ചെയ്യുന്നു · പരമാവധി 30 സെക്കൻഡ്');
 }catch(e){if(recordStream)recordStream.getTracks().forEach(t=>t.stop());rec=null;recordStream=null;status('മൈക്ക് തുറക്കാനായില്ല. ബ്രൗസറിലെ അനുമതി പരിശോധിക്കൂ.',true)}
 finally{by('record').disabled=false}
});
by('discard').addEventListener('click',()=>{setRecording(null);status('റെക്കോർഡിങ് അയയ്ക്കാതെ ഒഴിവാക്കി.')});
by('transcribe').addEventListener('click',async()=>{
 if(busy||!recording)return;
 const type=recording.type,ext=type.includes('mp4')?'mp4':type.includes('ogg')?'ogg':'webm';
 const f=new FormData();f.append('file',recording,'mic.'+ext);f.append('key',by('okey').value.trim());
 setBusy(true);status(demo?'ഓഫ്‌ലൈൻ പരീക്ഷണം…':'തിരഞ്ഞെടുത്ത റെക്കോർഡിങ് OpenAI-ലേക്ക് അയയ്ക്കുന്നു…');
 try{const r=await(await request('/api/transcribe',f,true)).json();by('question').value=r.text;setRecording(null);by('question').focus();status('എഴുത്ത് പരിശോധിച്ച് തിരുത്തിയശേഷം ചോദ്യം അയയ്ക്കൂ.')}
 catch(e){status(e.message,true)}finally{setBusy(false)}
});
by('clone').addEventListener('click',async()=>{
 if(voiceBusy)return;
 const sample=by('sample').files[0],label=by('label').value.trim();
 if(profiles.length>=10){status('പുതിയ ക്ലോണിന് മുമ്പ് ഒരു പ്രാദേശിക സ്ലോട്ട് ഒഴിവാക്കൂ.',true,true);return}
 if(!label||profiles.some(p=>p.label.toLowerCase()===label.toLowerCase())||!sample||sample.size>maxFile||!by('rights').checked||!by('upload').checked){
 status('പുതിയ പേര്, 15 MiB-യിൽ താഴെയുള്ള ഫയൽ, രണ്ട് സമ്മതങ്ങളും ആവശ്യമാണ്.',true,true);return}
 const f=new FormData();f.append('file',sample);f.append('label',label);f.append('key',by('ekey').value.trim());f.append('rights','yes');f.append('upload','yes');
 blockVoice(true);status(demo?'ഓഫ്‌ലൈൻ ക്ലോൺ പരീക്ഷണം…':'അനുമതിയുള്ള റെക്കോർഡിങ് ElevenLabs-ലേക്ക് അയയ്ക്കുന്നു…',false,true);
 try{const j=await(await request('/api/clone',f,true)).json();by('voiceid').value=j.voice_id;
 if(j.requires_verification){status('ElevenLabs പരിശോധന ആവശ്യമാണ്. അവരുടെ അക്കൗണ്ടിൽ അത് പൂർത്തിയാക്കിയശേഷം ഈ Voice ID സേവ് ചെയ്യൂ.',false,true)}
 else{try{await saveSlots([...profiles,{label,voice:j.voice_id}],profiles.length);status('പുതിയ ശബ്ദം പ്രാദേശിക സ്ലോട്ടിൽ സേവ് ചെയ്തു.',false,true)}catch(e){by('voiceid').value=j.voice_id;status('ശബ്ദം ഉണ്ടായി, പക്ഷേ സ്ലോട്ട് സേവ് ആയില്ല. ലഭിച്ച Voice ID സൂക്ഷിക്കൂ.',true,true)}}
 }catch(e){status(e.message,true,true)}finally{by('sample').value='';by('rights').checked=false;by('upload').checked=false;blockVoice(false)}
});
window.addEventListener('pagehide',()=>{by('okey').value='';by('ekey').value='';recording=null;if(recordStream)recordStream.getTracks().forEach(t=>t.stop());if(audioURL)URL.revokeObjectURL(audioURL)});
request('/api/profiles').then(r=>r.json()).then(p=>{profiles=p;refreshSlots(p.length?0:-1)}).catch(e=>status(e.message,true,true));

by('listVoices').addEventListener('click',async()=>{
 if(voiceBusy)return;
 blockVoice(true);
 try{
 available=await(await request('/api/my-voices',{eleven:by('ekey').value.trim()})).json();
 const sel=by('availableVoices'), placeholder=document.createElement('option');
 placeholder.textContent='— അക്കൗണ്ടിലെ ശബ്ദം തിരഞ്ഞെടുക്കുക —';placeholder.value='-1';sel.replaceChildren(placeholder);
 for(let i=0;i<available.length;i++){const o=document.createElement('option');o.value=i;o.textContent=available[i].label;sel.add(o)}
 sel.hidden=!available.length;
 status(available.length?'ഒരു ശബ്ദം തിരഞ്ഞെടുത്ത് സ്ലോട്ടിൽ സേവ് ചെയ്യൂ.':'തിരഞ്ഞെടുക്കാവുന്ന വ്യക്തിഗത ശബ്ദം കിട്ടിയില്ല. Voice ID നേരിട്ട് നൽകാം.',false,true);
 }catch(e){status(e.message,true,true)}finally{blockVoice(false)}
});
by('availableVoices').addEventListener('change',()=>{
 const p=available[Number(by('availableVoices').value)];if(!p)return;
 if(profiles.length<10){by('voices').value='-1';selectSlot(-1)}
 by('label').value=p.label;by('voiceid').value=p.voice;
 status(selected<0?'ഇത് പുതിയ സ്ലോട്ടായി സേവ് ചെയ്യാം.':'സേവ് ചെയ്താൽ തിരഞ്ഞെടുത്ത സ്ലോട്ട് മാറും.',false,true);
});
