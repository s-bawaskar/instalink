const $=s=>document.querySelector(s),$$=s=>[...document.querySelectorAll(s)];
let fastUrl='',inetUrl='',fails=0,token=null,device='',filter='all',query='',isLocal=false,ffmpeg=false,tab='inbox',unread=0,items=[],notes=[],cur=null,dirty=false,timer=null;
const picked=new Set(),busySet=new Set(),seen=new Set();let firstPaint=true;
const ICON=n=>`<svg class="i"><use href="#i-${n}"/></svg>`;
// The login token comes from the URL (?t=… — set by pairing and baked into the home-screen icon) or storage.
// iOS gives a home-screen app its own empty storage, so the URL is the source of truth and storage the backup.
{if(/[?&]nofast=1/.test(location.search))try{sessionStorage.setItem('nofast','1')}catch{}
  const m=location.search.match(/[?&]t=(\w+)/)||location.hash.match(/token=(\w+)/);
  if(m){token=m[1];try{localStorage.setItem('it',token)}catch{}}else{try{token=localStorage.getItem('it')}catch{}}
  // keep the token in the address so "Add to Home Screen" from here captures a self-logging-in link
  if(token&&!m){history.replaceState(null,'','/?t='+token)}else if(m&&location.hash)history.replaceState(null,'','/?t='+token);
  if(token){const mf=document.querySelector('link[rel=manifest]');if(mf)mf.href='/manifest.json?t='+token}}
const api=(p,o={})=>fetch(p,{...o,headers:{...(o.headers||{}),...(token?{'X-Token':token}:{})}});
const esc=s=>String(s??'').replace(/[&<>"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;'}[c]));
const ago=t=>{const s=(Date.now()-t)/1e3;return s<45?'now':s<3600?Math.max(1,Math.floor(s/60))+'m':s<86400?Math.floor(s/3600)+'h':new Date(t).toLocaleDateString(undefined,{month:'short',day:'numeric'})};
const sz=n=>n<1024?n+' B':n<1048576?(n/1024).toFixed(1)+' KB':n<1073741824?(n/1048576).toFixed(1)+' MB':(n/1073741824).toFixed(2)+' GB';
const extOf=n=>(String(n).split('.').pop()||'').toLowerCase();
const isImg=n=>/\.(jpe?g|png|gif|webp|bmp)$/i.test(n||'');
const EXTC={pdf:'#e5484d',zip:'#f59e0b',rar:'#f59e0b','7z':'#f59e0b',mp3:'#10b981',wav:'#10b981',m4a:'#10b981',flac:'#10b981',ogg:'#10b981',mp4:'#8b5cf6',mov:'#8b5cf6',mkv:'#8b5cf6',webm:'#8b5cf6',avi:'#8b5cf6',doc:'#3b82f6',docx:'#3b82f6',txt:'#64748b',md:'#64748b',csv:'#16a34a',xlsx:'#16a34a',json:'#f97316',html:'#f97316',heic:'#ec4899',heif:'#ec4899',jpg:'#ec4899',jpeg:'#ec4899',png:'#06b6d4',webp:'#06b6d4',bmp:'#06b6d4',tiff:'#06b6d4',gif:'#a855f7'};
const colorOf=e=>EXTC[e]||'#6366f1';
const fileTile=(n,s)=>{const e=extOf(n);return `<div class="ftile" style="--c:${colorOf(e)}${s?`;width:${s}px;height:${s}px`:''}">${esc(e.slice(0,4).toUpperCase()||'FILE')}</div>`};
const host=u=>{try{return new URL(u).hostname.replace(/^www\./,'')}catch{return ''}};
const fileUrl=i=>`/files/${i.id}${token?'?t='+token:''}`;
const dayLabel=t=>{const d=new Date(t),n=new Date(),st=x=>new Date(x.getFullYear(),x.getMonth(),x.getDate()).getTime(),k=Math.round((st(n)-st(d))/864e5);return k<1?'Today':k<2?'Yesterday':d.toLocaleDateString(undefined,{weekday:'long',month:'short',day:'numeric'})};

// ---- theme ----
function applyTheme(t){if(t)document.documentElement.dataset.theme=t;const dark=document.documentElement.dataset.theme?document.documentElement.dataset.theme==='dark':matchMedia('(prefers-color-scheme:dark)').matches;
  $$('[data-theme-toggle] use').forEach(u=>u.setAttribute('href',dark?'#i-sun':'#i-moon'));const m=$('meta[name=theme-color]');if(m)m.content=dark?'#090b12':'#f3f4f9'}
try{const t=localStorage.getItem('theme');if(t)document.documentElement.dataset.theme=t}catch{}
applyTheme();
$$('[data-theme-toggle]').forEach(b=>b.onclick=()=>{const dark=document.documentElement.dataset.theme?document.documentElement.dataset.theme==='dark':matchMedia('(prefers-color-scheme:dark)').matches;const t=dark?'light':'dark';try{localStorage.setItem('theme',t)}catch{}applyTheme(t)});

// ---- toast / clipboard helpers ----
let tt;const toast=(m,type)=>{const t=$('#toast');t.querySelector('span').textContent=m;t.classList.toggle('err',type==='err');t.querySelector('use').setAttribute('href',type==='err'?'#i-x':'#i-check');t.classList.add('show');clearTimeout(tt);tt=setTimeout(()=>t.classList.remove('show'),2400)};
async function copyText(t){
  try{if(navigator.clipboard&&window.isSecureContext){await navigator.clipboard.writeText(t);return true}}catch{}
  const a=document.createElement('textarea');a.value=t;a.setAttribute('readonly','');a.style.cssText='position:fixed;top:0;left:0;opacity:0;font-size:16px';document.body.appendChild(a);a.focus();a.select();a.setSelectionRange(0,1e9);
  let ok=false;try{ok=document.execCommand('copy')}catch{}a.remove();return ok}
async function copyImage(url){ // async-clipboard image copy (needs a secure context)
  if(!(window.ClipboardItem&&navigator.clipboard&&window.isSecureContext))return false;
  try{const b=await (await fetch(url)).blob();let png=b;
    if(b.type!=='image/png'){const bm=await createImageBitmap(b),c=document.createElement('canvas');c.width=bm.width;c.height=bm.height;c.getContext('2d').drawImage(bm,0,0);png=await new Promise(r=>c.toBlob(r,'image/png'))}
    await navigator.clipboard.write([new ClipboardItem({'image/png':png})]);return true}catch{return false}}
async function copyItem(it){
  if(it.kind!=='file'){return await copyText(it.text)?(toast('Copied'),true):(toast('Copy failed','err'),false)}
  if(isLocal){const r=await api('/api/items/clip?id='+it.id);if(r.ok){toast(isImg(it.name)?'Image copied — paste it anywhere':'File copied — paste it in Explorer or any app');return true}toast('Copy failed: '+await r.text(),'err');return false}
  if(isImg(it.name)&&await copyImage(fileUrl(it))){toast('Image copied');return true}
  toast('Your browser can\'t copy this here — use Download','err');return false}

// Home-screen apps on iOS open download links in a viewer with no share button; the share sheet has "Save to Files".
let canShare=false; // set in init() once we know this isn't the PC
async function shareItem(it){
  try{const b=await (await fetch(fileUrl(it))).blob(),f=new File([b],it.name,{type:b.type||'application/octet-stream'});
    if(navigator.canShare&&!navigator.canShare({files:[f]})){toast('Can\'t share this file type','err');return}
    await navigator.share({files:[f]})}
  catch(e){if(e&&e.name!=='AbortError')toast('Share failed — try again','err')}}

// ---- sheets ----
const sheet=$('#sheet');function openSheet(title,html){$('#sheetT').textContent=title;$('#sheetB').innerHTML=html;if(!sheet.open)sheet.showModal()}
$$('dialog').forEach(d=>{d.addEventListener('click',e=>{if(e.target===d||e.target.closest('[data-close]'))d.close()})});

// ---- init / live ----
async function init(){
  let r;try{r=await api('/api/me')}catch{r=null}
  if(!r&&++fails>=3&&inetUrl&&location.protocol==='http:'&&!/^(localhost|127\.)/.test(location.hostname)){
    location.replace(inetUrl+'/?t='+token+'&nofast=1');return} // direct Wi-Fi link is gone (left home): use the internet one
  if(!r){ // PC asleep, Instalink not running, off Wi-Fi, or the PC's address changed — say so and keep trying
    $('#offline').classList.remove('hide');$('#unpaired').classList.add('hide');$('#app').classList.add('hide');clearTimeout(window._retry);window._retry=setTimeout(init,4000);return}
  $('#offline').classList.add('hide');
  if(!r.ok){$('#unpaired').classList.remove('hide');return}
  fails=0;const me=await r.json();isLocal=me.local;
  if(me.inet){inetUrl=me.inet;try{localStorage.setItem('inet',me.inet)}catch{}}
  isLocal=me.local;canShare=!isLocal&&!!navigator.share;device=me.device;ffmpeg=me.ffmpeg;
  $('#who').textContent=me.device;$('#app').classList.remove('hide');
  $('#scLocal').classList.toggle('hide',!isLocal);$('#scPhone').classList.toggle('hide',isLocal);
  if(isLocal){$('#pairbox').classList.remove('hide');$('#setbox').classList.remove('hide');$('#autobox').classList.remove('hide');newQR();loadSettings();loadAuto();api('/api/shell').then(r=>r.json()).then(j=>$('#sShell').checked=j.on).catch(()=>{})}
  renderDevices(me.devices);
  const base=location.origin,t=token||'<phone token>';
  $('#scLink').textContent=`${base}/api/send?t=${t}`;$('#scClip').textContent=`${base}/api/clipboard?t=${t}`;$('#scFile').textContent=`${base}/api/upload?t=${t}&name=<filename>`;
  [items,notes]=await Promise.all([api('/api/items').then(r=>r.json()),api('/api/notes').then(r=>r.json())]);
  renderItems();renderNotes();live();fetchStage();
  if(!isLocal&&location.protocol==='https:')checkFast();
  try{const t0=localStorage.getItem('tab');if(t0&&t0!=='inbox')go(t0)}catch{}
  if(location.hash==='#quicknote'){history.replaceState(null,'',location.pathname);go('notes');await $('#newnote').onclick();$('#ntitle').value='';$('#nbody').focus()}
}
// Opened through the internet relay while actually at home? Offer the direct LAN address for full-speed files.
async function checkFast(){
  try{const j=await (await api('/api/lan')).json();if(!j.url)return;
    fastUrl=j.url+'/?t='+token;
    let skip=false;try{skip=sessionStorage.getItem('nofast')==='1'}catch{}
    // at home: Wi-Fi comes first, so go straight to the direct link unless we just fell back from it
    if(j.same&&!skip){location.replace(fastUrl);return}
    if(j.same){const a=$('#fast');a.href=fastUrl;a.classList.remove('hide')}
    $$('#live,#live2').forEach(p=>{p.style.cursor='pointer';p.title='Tap to try the direct Wi-Fi link'})}catch{}
}
// manual switch: the phone's IP can be masked (iCloud Private Relay), so detection may miss a home network
$$('#live,#live2').forEach(p=>p.onclick=()=>{
  if(fastUrl&&location.protocol==='https:'){if(confirm('Try the direct home Wi-Fi link? It only works when this phone is on the same network as the PC.'))location.href=fastUrl}
  else if(inetUrl&&location.protocol==='http:'&&!isLocal&&confirm('Switch to the internet link?'))location.href=inetUrl+'/?t='+token+'&nofast=1'});
async function refresh(){
  try{const [ri,rn]=await Promise.all([api('/api/items'),api('/api/notes')]);if(!ri.ok||!rn.ok)return;
    items=await ri.json();notes=await rn.json();
    if(cur&&!dirty){const f=notes.find(n=>n.id===cur.id);if(f&&f.version!==cur.version){cur=f;$('#ntitle').value=f.title;$('#nbody').value=f.body}}
    renderItems();renderNotes()}catch{}
}
// how this device reaches the PC: on the PC itself, direct over Wi-Fi (http LAN address), or via the VPS (https)
const route=()=>isLocal?'This PC':location.protocol==='https:'?'Internet':'Wi-Fi';
function setLive(on){$$('#live,#live2').forEach(p=>{p.classList.toggle('on',on);p.querySelector('b').textContent=on?'Live · '+route():'Offline'})}
function live(){
  const es=new EventSource('/api/events'+(token?'?t='+token:''));
  es.onopen=()=>{setLive(true);flushPending();refresh()};es.onerror=()=>setLive(false);
  document.addEventListener('visibilitychange',()=>{if(!document.hidden)refresh()});
  setInterval(()=>{if(!document.hidden)refresh()},30000);
  es.onmessage=e=>{const m=JSON.parse(e.data);
    if(m.type==='item'){if(!items.find(i=>i.id===m.data.id)){items.unshift(m.data);if(tab!=='inbox'&&m.data.from!==device){unread++;badge()}renderItems()}}
    else if(m.type==='itemdel'){items=items.filter(i=>i.id!==m.data);picked.delete(m.data);renderItems()}
    else if(m.type==='note'){const i=notes.findIndex(n=>n.id===m.data.id);if(i<0)notes.unshift(m.data);else notes[i]=m.data;
      if(cur&&cur.id===m.data.id&&!dirty){cur=m.data;$('#ntitle').value=cur.title;$('#nbody').value=cur.body}
      notes.sort((a,b)=>b.updated-a.updated);renderNotes()}
    else if(m.type==='notedel'){notes=notes.filter(n=>n.id!==m.data);if(cur&&cur.id===m.data)closeNote();renderNotes()}
    else if(m.type==='stage')fetchStage();
    else if(m.type==='toast')toast(m.data)};
}
function badge(){const b=$('#unread');b.textContent=unread>99?'99+':unread;b.classList.toggle('hide',!unread)}

// ---- tabs ----
const TABS=['inbox','send','convert','notes','devices'];
function go(t){if(!TABS.includes(t))t='inbox';tab=t;try{localStorage.setItem('tab',t)}catch{}
  $$('#tabs button').forEach(x=>x.classList.toggle('on',x.dataset.tab===t));
  TABS.forEach(n=>$('#tab-'+n).classList.toggle('hide',n!==t));
  if(t==='inbox'){unread=0;badge()}mergeBar();scrollTo({top:0})}
$$('#tabs button').forEach(b=>b.onclick=()=>go(b.dataset.tab));

// ---- inbox ----
const FILTERS=[['all','All'],['link','Links'],['text','Text'],['file','Files'],['img','Images']];
const inFilter=(i,f)=>f==='all'||(f==='img'?i.kind==='file'&&isImg(i.name):i.kind===f);
function renderChips(){$('#chips').innerHTML=FILTERS.map(([k,l])=>{const n=items.filter(i=>inFilter(i,k)).length;return `<button data-f="${k}" class="${filter===k?'on':''}">${l}${k!=='all'&&n?`<small>${n}</small>`:''}</button>`}).join('')}
function renderItems(){
  renderChips();
  const q=query.toLowerCase();
  const vis=items.filter(i=>inFilter(i,filter)&&(!q||(i.text||'').toLowerCase().includes(q)||(i.name||'').toLowerCase().includes(q)||(i.from||'').toLowerCase().includes(q)));
  let html='',last='',k=0;
  for(const i of vis){
    const d=dayLabel(i.time);if(d!==last){html+=`<div class="day">${esc(d)}</div>`;last=d}
    const isNew=!seen.has(i.id);seen.add(i.id);
    const cls=['it',isNew?'in':'',picked.has(i.id)?'picked':'',busySet.has(i.id)?'busy':''].join(' ');
    const fileAttr=i.kind==='file'?' data-file':'';
    const dly=firstPaint?` style="--d:${Math.min(k++,10)*35}ms"`:'';
    const who=i.from===device?'This device':i.from==='laptop'?'PC':i.from;
    const meta=`${ICON(i.from==='laptop'?'laptop':'phone')}${esc(who)} · <span title="${new Date(i.time).toLocaleString()}">${ago(i.time)}</span>`;
    let lead,body,acts='';
    if(i.kind==='link'){lead=`<div class="lead kt link">${ICON('link')}</div>`;
      body=`<div class="ti"><a href="${esc(i.text)}" target="_blank" rel="noopener">${esc(host(i.text)||i.text)}</a></div><div class="sub"><span class="u">${esc(i.text)}</span></div><div class="sub">${meta}</div>`;
      acts=`<button class="icon-btn" data-a="copy" title="Copy link">${ICON('copy')}</button><a class="icon-btn" href="${esc(i.text)}" target="_blank" rel="noopener" title="Open">${ICON('ext')}</a>`}
    else if(i.kind==='file'){
      lead=isImg(i.name)?`<div class="lead"><img data-a="view" loading="lazy" decoding="async" src="${fileUrl(i)}" alt="${esc(i.name)}"></div>`:`<div class="lead">${fileTile(i.name)}</div>`;
      const pdf=extOf(i.name)==='pdf'?`<button class="sel" data-a="pick" aria-label="Select to merge">${ICON('check')}</button>`:'';
      if(pdf)lead=lead.replace(/<\/div>$/,pdf+'</div>');
      body=`<div class="ti"><a href="${fileUrl(i)}" download="${esc(i.name)}">${esc(i.name)}</a></div><div class="sub">${sz(i.size)} · ${meta}</div>`;
      acts=`<button class="icon-btn" data-a="copy" title="${isLocal?'Copy to clipboard':'Copy'}">${ICON('copy')}</button>${canShare?`<button class="icon-btn" data-a="share" title="Save / Share">${ICON('share')}</button>`:`<a class="icon-btn" href="${fileUrl(i)}" download="${esc(i.name)}" title="Download">${ICON('download')}</a>`}<button class="icon-btn" data-a="conv" title="Convert">${ICON('sparkle')}</button>`}
    else{lead=`<div class="lead kt text">${ICON('type')}</div>`;
      body=`<div class="ti tx" data-a="expand">${esc(i.text)}</div><div class="sub">${meta}</div>`;
      acts=`<button class="icon-btn" data-a="copy" title="Copy">${ICON('copy')}</button>`}
    html+=`<div class="${cls}" data-id="${i.id}"${fileAttr}${dly}>${lead}<div style="min-width:0">${body}</div><div class="ac">${acts}<button class="icon-btn d" data-a="del" title="Remove">${ICON('trash')}</button></div></div>`;
  }
  $('#items').innerHTML=html||`<div class="empty"><div class="big">${ICON(items.length?'search':'inbox')}</div><b>${items.length?'No matches':'Nothing here yet'}</b><span>${items.length?'Try a different filter or search.':'Paste something above, or send a file from your other device.'}</span></div>`;
  firstPaint=false;renderRecent();clipBar();mergeBar();
}
$('#chips').onclick=e=>{const b=e.target.closest('[data-f]');if(!b)return;filter=b.dataset.f;renderItems()};
let qt;$('#q').oninput=e=>{clearTimeout(qt);qt=setTimeout(()=>{query=e.target.value.trim();renderItems()},120)};
$('#items').onclick=async e=>{
  const el=e.target.closest('[data-a]');if(!el)return;const card=el.closest('[data-id]');const it=items.find(i=>i.id===card.dataset.id);if(!it)return;
  const a=el.dataset.a;
  if(a==='copy'){const ok=await copyItem(it);if(ok){el.classList.add('ok');el.innerHTML=ICON('check');setTimeout(()=>{el.classList.remove('ok');el.innerHTML=ICON('copy')},1300)}}
  else if(a==='del'){card.style.transition='opacity .2s,transform .2s';card.style.opacity=0;card.style.transform='translateX(24px)';await api('/api/items/delete?id='+it.id);toast('Removed')}
  else if(a==='share')shareItem(it);
  else if(a==='conv')openConvert(it.id);
  else if(a==='expand')el.classList.toggle('open');
  else if(a==='view')openLightbox(it);
  else if(a==='pick'){picked.has(it.id)?picked.delete(it.id):picked.add(it.id);card.classList.toggle('picked',picked.has(it.id));mergeBar()}};
function mergeBar(){const n=[...picked].filter(id=>items.find(i=>i.id===id)).length;$('#mergebar').classList.toggle('hide',n<2||tab!=='inbox');$('#mergeN').textContent=`${n} PDFs selected`}
$('#merge').onclick=async()=>{const ids=[...picked];await runTool('pdf-merge',ids.join(','),'',{busy:ids})};
$('#mergeX').onclick=()=>{picked.clear();renderItems()};
function openLightbox(it){$('#lbImg').src=fileUrl(it);$('#lbDl').href=fileUrl(it);$('#lbDl').download=it.name;$('#lbDl').onclick=canShare?e=>{e.preventDefault();shareItem(it)}:null;$('#lbCp').onclick=()=>copyItem(it);$('#lb').showModal()}

// convert menu for an inbox file (sheet), shared op execution, crop
const fetchOps=id=>api('/api/tools/ops?id='+id).then(r=>r.json());
const withCrop=(ops,name)=>isImg(name)?[...ops,{op:'crop',label:'Crop',kind:'tool'}]:ops;
let sheetOps=[],sheetId='',sheetName='';
const opTile=(o,k)=>`<button class="tile" data-op="${k}" style="--c:${colorOf(o.arg)};--d:${k*25}ms">${esc(o.label)}${o.needs?' ⚠':''}</button>`;
function opsSections(ops){
  const idx=ops.map((o,k)=>[o,k]),fm=idx.filter(([o])=>o.kind==='fmt'),pr=idx.filter(([o])=>o.kind==='preset'),ot=idx.filter(([o])=>o.kind!=='fmt'&&o.kind!=='preset');
  const row=([o,k])=>`<button data-op="${k}">${ICON(o.op==='crop'?'crop':'sparkle')}${esc(o.label)}${o.prompt?'…':''}${o.needs?' (needs FFmpeg)':''}</button>`;
  return (fm.length?`<div class="lbl" style="margin-top:6px">Convert to</div><div class="tiles" style="margin-top:0">${fm.map(([o,k])=>opTile(o,k)).join('')}</div>`:'')
    +(pr.length?`<div class="lbl">Presets</div><div class="lst">${pr.map(row).join('')}</div>`:'')
    +(ot.length?`<div class="lbl">Tools</div><div class="lst">${ot.map(row).join('')}</div>`:'')}
async function openConvert(id){
  const it=items.find(i=>i.id===id);if(!it)return;sheetId=id;sheetName=it.name;
  openSheet('Convert '+it.name,'<div class="empty" style="padding:20px">Loading…</div>');
  const ops=withCrop(await fetchOps(id),it.name);sheetOps=ops;
  $('#sheetB').innerHTML=ops.length?opsSections(ops):'<div class="empty" style="padding:20px"><b>Nothing to convert</b><span>No conversions for this file type.</span></div>'}
// run one chosen op on one inbox file (used by the sheet and the wheel)
async function chooseOp(o,id){
  if(o.needs){toast('Install FFmpeg first (Devices tab on the PC)','err');return}
  if(o.op==='crop'){sheet.close();openCrop(id);return}
  let arg=o.arg||'';
  if(o.prompt){const v=await askArg(o);if(v===null)return;arg=v}else sheet.close();
  await runTool(o.op,id,arg,{busy:[id]})}
$('#sheetB').addEventListener('click',e=>{const b=e.target.closest('[data-op]');if(b){const o=sheetOps[b.dataset.op];if(o)chooseOp(o,sheetId)}});

// crop dialog: drag to draw/move, corners to resize, optional aspect lock; sends fractions to the server
let crop={id:'',x:.1,y:.1,w:.8,h:.8,ar:0,nw:1,nh:1},cdrag=null;
const clamp=(v,a,b)=>Math.max(a,Math.min(b,v));
function cropDraw(){const b=$('#cropBox');b.style.left=crop.x*100+'%';b.style.top=crop.y*100+'%';b.style.width=crop.w*100+'%';b.style.height=crop.h*100+'%';
  $('#cropInfo').textContent=`${Math.round(crop.w*crop.nw)} × ${Math.round(crop.h*crop.nh)} px`}
function cropAspect(ar){crop.ar=ar;if(ar){const k=ar*crop.nh/crop.nw;let w=crop.w,h=w/k;if(h>1-crop.y||h>1){h=Math.min(1-crop.y,1);w=h*k}if(w>1-crop.x){w=1-crop.x;h=w/k}crop.w=w;crop.h=h}cropDraw()}
function openCrop(id){
  crop={id,x:.1,y:.1,w:.8,h:.8,ar:0,nw:1,nh:1};const img=$('#cropImg');
  $$('#cropAsp button').forEach(b=>b.classList.toggle('on',b.dataset.ar==='0'));
  img.onload=()=>{crop.nw=img.naturalWidth;crop.nh=img.naturalHeight;cropDraw()};img.src=fileUrl({id});
  if(!$('#crop').open)$('#crop').showModal();cropDraw()}
$('#cropAsp').onclick=e=>{const b=e.target.closest('button');if(!b)return;$$('#cropAsp button').forEach(x=>x.classList.toggle('on',x===b));cropAspect(+b.dataset.ar)};
{const st=$('#cropStage'),pt=e=>{const r=st.getBoundingClientRect();return[clamp((e.clientX-r.left)/r.width,0,1),clamp((e.clientY-r.top)/r.height,0,1)]};
  st.onpointerdown=e=>{const [px,py]=pt(e),h=e.target.dataset.h;
    if(h)cdrag={m:'resize',h,o:{...crop}};else if(e.target.id==='cropBox')cdrag={m:'move',sx:px,sy:py,o:{...crop}};else{cdrag={m:'new',sx:px,sy:py};crop.x=px;crop.y=py;crop.w=crop.h=0}
    st.setPointerCapture(e.pointerId);e.preventDefault()};
  st.onpointermove=e=>{if(!cdrag)return;const [px,py]=pt(e);
    if(cdrag.m==='move'){crop.x=clamp(cdrag.o.x+px-cdrag.sx,0,1-crop.w);crop.y=clamp(cdrag.o.y+py-cdrag.sy,0,1-crop.h)}
    else{let ax,ay;if(cdrag.m==='new'){ax=cdrag.sx;ay=cdrag.sy}else{const o=cdrag.o;ax=cdrag.h.includes('w')?o.x+o.w:o.x;ay=cdrag.h.includes('n')?o.y+o.h:o.y}
      let w=Math.abs(px-ax),h=Math.abs(py-ay);
      if(crop.ar){const k=crop.ar*crop.nh/crop.nw;if(w/k>h)h=w/k;else w=h*k}
      let x=px<ax?ax-w:ax,y=py<ay?ay-h:ay;x=Math.max(0,x);y=Math.max(0,y);w=Math.min(w,1-x);h=Math.min(h,1-y);Object.assign(crop,{x,y,w,h})}
    cropDraw()};
  st.onpointerup=st.onpointercancel=()=>{cdrag=null}}
$('#cropGo').onclick=()=>{if(crop.w<.02||crop.h<.02){toast('Draw a crop area first','err');return}
  const c=[crop.x,crop.y,crop.w,crop.h].map(v=>v.toFixed(4)).join(',');$('#crop').close();runTool('img-adv',crop.id,'crop='+c,{busy:[crop.id]})};

// radial wheel: Ctrl+press & slide (mouse), right-click, or long-press (touch) on a file
let wheel=null,blockClick=false; // the click that follows a hold-and-slide release must not open the card's own action
addEventListener('pointerup',()=>{if(blockClick)setTimeout(()=>blockClick=false,350)},true);
$('#items').addEventListener('click',e=>{if(blockClick){e.stopPropagation();e.preventDefault()}},true);
const wheelLabel=o=>o.kind==='fmt'?o.label:o.op==='crop'?'Crop':o.kind==='preset'?o.label.split(/[ (/]/)[0]:o.label.replace('…','').split(' ')[0];
async function openWheel(it,x,y,mode){
  closeWheel();const token0=wheel={};
  const ops=withCrop(await fetchOps(it.id),it.name);if(wheel!==token0||!ops.length){if(wheel===token0)wheel=null;if(!ops.length)toast('Nothing to convert for this file');return}
  const fm=ops.filter(o=>o.kind==='fmt'),pr=ops.filter(o=>o.kind==='preset'),ot=ops.filter(o=>o.kind!=='fmt'&&o.kind!=='preset');
  const tools=[...ot.filter(o=>o.op==='crop'),...ot.filter(o=>o.op!=='crop')];
  let slots=[...fm.slice(0,5),...pr.slice(0,2),...tools.slice(0,3)];
  const more=ops.length>slots.length;if(more)slots.push({op:'more',label:'More',kind:'tool'});
  const n=slots.length,R=n>9?134:n>7?120:106,m=R+42,cx=clamp(x,Math.min(m,innerWidth/2),Math.max(innerWidth-m,innerWidth/2)),cy=clamp(y,Math.min(m,innerHeight/2),Math.max(innerHeight-m,innerHeight/2));
  const el=$('#wheel');el.classList.remove('hide');
  el.innerHTML=`<div class="wh" style="left:${cx}px;top:${cy}px"><div class="wring" style="left:${-R}px;top:${-R}px;width:${2*R}px;height:${2*R}px"></div><div class="wc"><div>${esc(it.name.length>18?it.name.slice(0,15)+'…':it.name)}<small id="wcs">${mode==='hold'?'slide, then release':'tap an option'}</small></div></div>${slots.map((o,i)=>{
    const a=-Math.PI/2+i*2*Math.PI/n,dx=Math.round(Math.cos(a)*R),dy=Math.round(Math.sin(a)*R);
    const inner=o.kind==='fmt'?esc(o.label):`${ICON(o.op==='crop'?'crop':o.op==='more'?'plus':'sparkle')}<span>${esc(o.op==='more'?'More':wheelLabel(o))}</span>`;
    return `<button class="ws" data-i="${i}" title="${esc(o.label)}" style="--dx:${dx}px;--dy:${dy}px;--d:${i*22}ms;--c:${o.kind==='fmt'?colorOf(o.arg):o.op==='more'?'#64748b':'#7c83ff'}">${inner}</button>`}).join('')}</div>`;
  wheel={slots,it,cx,cy,mode,hot:-1,live:true};blockClick=true;
  if(navigator.vibrate)try{navigator.vibrate(8)}catch{}}
function closeWheel(){wheel=null;const el=$('#wheel');el.classList.add('hide');el.innerHTML=''}
function wheelHot(i){if(!wheel||wheel.hot===i)return;wheel.hot=i;$$('#wheel .ws').forEach((b,k)=>b.classList.toggle('hot',k===i));
  const s=$('#wcs');if(s&&wheel.slots)s.textContent=i<0?(wheel.mode==='hold'?'slide, then release':'tap an option'):(wheel.slots[i].kind==='fmt'?'Convert to '+wheel.slots[i].label:wheel.slots[i].label)}
function wheelPick(i){const w=wheel;if(!w||!w.slots)return;const o=w.slots[i];closeWheel();if(!o)return;
  if(o.op==='more'){openConvert(w.it.id);return}chooseOp(o,w.it.id)}
addEventListener('pointermove',e=>{if(!wheel||!wheel.slots||wheel.mode!=='hold')return;const dx=e.clientX-wheel.cx,dy=e.clientY-wheel.cy;
  if(Math.hypot(dx,dy)<34){wheelHot(-1);return}
  let a=Math.atan2(dy,dx)+Math.PI/2;if(a<0)a+=2*Math.PI;const n=wheel.slots.length;wheelHot(Math.round(a/(2*Math.PI/n))%n)});
addEventListener('pointerup',()=>{if(!wheel||!wheel.slots||wheel.mode!=='hold')return;if(wheel.hot>=0)wheelPick(wheel.hot);else wheel.mode='tap'});
$('#wheel').addEventListener('click',e=>{if(!wheel)return;const b=e.target.closest('.ws');if(b)wheelPick(+b.dataset.i);else if(wheel.mode==='tap')closeWheel()});
addEventListener('keydown',e=>{if(e.key==='Escape'&&wheel)closeWheel()});
{let lp=null;const fileCard=e=>{const c=e.target.closest('.it[data-file]');return c&&!e.target.closest('button,input,.ac')?items.find(i=>i.id===c.dataset.id):null};
  $('#items').addEventListener('pointerdown',e=>{const it=fileCard(e);if(!it)return;const x=e.clientX,y=e.clientY;
    if(e.pointerType==='mouse'){if(e.ctrlKey&&e.button===0){e.preventDefault();openWheel(it,x,y,'hold')}return}
    lp={t:setTimeout(()=>{lp=null;openWheel(it,x,y,'tap')},480),x,y}});
  addEventListener('pointermove',e=>{if(lp&&Math.hypot(e.clientX-lp.x,e.clientY-lp.y)>10){clearTimeout(lp.t);lp=null}},{passive:true});
  ['pointerup','pointercancel'].forEach(v=>addEventListener(v,()=>{if(lp){clearTimeout(lp.t);lp=null}}));
  $('#items').addEventListener('contextmenu',e=>{const c=e.target.closest('.it[data-file]');if(!c)return;e.preventDefault();const it=items.find(i=>i.id===c.dataset.id);if(it&&e.pointerType!=='touch'&&e.button!==undefined)openWheel(it,e.clientX,e.clientY,'tap')})}

async function runTool(op,ids,arg,{quiet,busy=[]}={}){
  busy.forEach(b=>busySet.add(b));if(busy.length)renderItems();
  let it=null;
  try{const r=await api(`/api/tools/run?op=${op}&ids=${ids}&arg=${encodeURIComponent(arg)}`);
    if(!r.ok)toast('Failed: '+(await r.text()),'err');
    else{picked.clear();it=await r.json();it.conv=true;const x=items.find(i=>i.id===it.id);if(x)x.conv=true;else items.unshift(it);if(!quiet)toast('Done — saved to your Inbox')}}
  catch{toast('Network error','err')}
  busy.forEach(b=>busySet.delete(b));renderItems();return it}

// ---- sending: text + files ----
async function sendText(v){v=v.trim();if(!v)return false;try{const r=await api('/api/send',{method:'POST',body:v});if(!r.ok)throw 0;return true}catch{toast('Send failed','err');return false}}
function upload(f){return new Promise(res=>{
  const row=document.createElement('div');row.className='tr';row.innerHTML=`${fileTile(f.name)}<div class="t"><b>${esc(f.name)}</b><div class="pg"><i></i></div></div><span class="pc">0%</span>`;
  $('#tray').appendChild(row);const bar=row.querySelector('i'),pc=row.querySelector('.pc');
  const x=new XMLHttpRequest();x.open('POST','/api/upload?name='+encodeURIComponent(f.name));if(token)x.setRequestHeader('X-Token',token);
  x.upload.onprogress=e=>{if(e.lengthComputable){const p=Math.round(e.loaded/e.total*100);bar.style.width=p+'%';pc.textContent=p+'%'}};
  const fin=ok=>{pc.innerHTML=ICON(ok?'check':'x');row.classList.add(ok?'ok':'err');setTimeout(()=>row.remove(),ok?1100:4500)};
  x.onload=()=>{if(x.status===200){fin(true);try{res(JSON.parse(x.responseText))}catch{res(null)}}else{fin(false);res(null)}};
  x.onerror=()=>{fin(false);res(null)};x.send(f)})}
// upload a few at a time: a big multi-select otherwise copies every file at once and stalls the PC
async function uploadAll(fs,n=2){const out=new Array(fs.length);let k=0;
  await Promise.all(Array.from({length:Math.min(n,fs.length)},async()=>{while(k<fs.length){const i=k++;out[i]=await upload(fs[i])}}));return out}
async function sendFiles(fs){return (await uploadAll(fs)).filter(Boolean).length}
const stamp=()=>{const d=new Date(),p=n=>String(n).padStart(2,'0');return `${d.getFullYear()}${p(d.getMonth()+1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}`};
const nameFix=(f,i=0)=>!f.name||/^(image|blob)\.(png|jpe?g|gif|webp)$/i.test(f.name)?new File([f],`pasted-${stamp()}${i?'-'+i:''}.${(f.type.split('/')[1]||'png').replace('jpeg','jpg')}`,{type:f.type}):f;
const filesFrom=dt=>{if(!dt)return[];let fs=[...(dt.items||[])].filter(i=>i.kind==='file').map(i=>i.getAsFile()).filter(Boolean);if(!fs.length)fs=[...(dt.files||[])];return fs.map(nameFix)};
const coarse=matchMedia('(pointer:coarse)').matches;

// composer: type or paste text, paste/drop/attach images & files, send all at once
function mkComposer(el){
  const ta=el.querySelector('textarea'),att=el.querySelector('.att'),fi=el.querySelector('input[type=file]'),send=el.querySelector('.send'),pb=el.querySelector('.pastebtn');
  let files=[],urls=[];
  const fit=()=>{ta.style.height='auto';ta.style.height=Math.min(ta.scrollHeight,170)+'px'};
  const render=()=>{urls.forEach(URL.revokeObjectURL);urls=[];att.innerHTML='';
    files.forEach((f,i)=>{const d=document.createElement('div');d.className='ach';let th;if(/^image\//.test(f.type)){const u=URL.createObjectURL(f);urls.push(u);th=`<img src="${u}" alt="">`}else th=fileTile(f.name);
      d.innerHTML=`${th}<span>${esc(f.name)}</span><button data-i="${i}" aria-label="Remove">${ICON('x')}</button>`;att.appendChild(d)});
    send.disabled=!(files.length||ta.value.trim())};
  const add=fs=>{if(fs.length){files.push(...fs);render();toast(fs.length>1?fs.length+' attached':'Attached — press Send')}};
  att.onclick=e=>{const b=e.target.closest('button');if(b){files.splice(+b.dataset.i,1);render()}};
  ta.oninput=()=>{fit();send.disabled=!(files.length||ta.value.trim())};
  ta.addEventListener('paste',e=>{const fs=filesFrom(e.clipboardData);if(fs.length){e.preventDefault();add(fs)}});
  fi.onchange=()=>{add([...fi.files]);fi.value=''};
  ta.onkeydown=e=>{if(e.key==='Enter'&&(e.ctrlKey||e.metaKey||(!e.shiftKey&&!coarse))){e.preventDefault();send.click()}};
  ['dragover','dragenter'].forEach(v=>el.addEventListener(v,e=>{e.preventDefault();e.stopPropagation();el.classList.add('over')}));
  ['dragleave','drop'].forEach(v=>el.addEventListener(v,e=>{e.preventDefault();el.classList.remove('over')}));
  el.addEventListener('drop',e=>{e.stopPropagation();ov(false);add([...e.dataTransfer.files])});
  if(navigator.clipboard&&navigator.clipboard.read&&window.isSecureContext){pb.classList.remove('hide');pb.onclick=async()=>{
    try{const cis=await navigator.clipboard.read(),out=[];let text='';
      for(const ci of cis){for(const t of ci.types){if(t.startsWith('image/')){const b=await ci.getType(t);out.push(nameFix(new File([b],'image.png',{type:b.type}),out.length))}else if(t==='text/plain'&&!text){text=await (await ci.getType(t)).text()}}}
      if(out.length)add(out);if(text&&!out.length){ta.value=(ta.value?ta.value+'\n':'')+text;ta.oninput()}if(!out.length&&!text)toast('Clipboard is empty')}
    catch{toast('Clipboard blocked — press Ctrl+V in the box','err');ta.focus()}}}
  send.onclick=async()=>{const t=ta.value,fs=files.slice();if(!t.trim()&&!fs.length)return;send.disabled=true;
    const [ok,n]=await Promise.all([t.trim()?sendText(t):true,fs.length?sendFiles(fs):0]);
    if(ok){ta.value='';fit()}if(n===fs.length){files=[];render()}else files=fs.slice(n);render();
    if(ok&&n===fs.length)toast(fs.length&&t.trim()?'Sent message + '+n+' file'+(n>1?'s':''):fs.length?'Sent '+n+' file'+(n>1?'s':''):'Sent');
    else if(n<fs.length)toast('Some files failed','err')};
  return {ta,add};
}
const compA=mkComposer($('#compA')),compB=mkComposer($('#compB'));
$('#sendclip').onclick=async()=>{
  try{const cis=await navigator.clipboard.read(),out=[];let text='';
    for(const ci of cis)for(const t of ci.types){if(t.startsWith('image/')){const b=await ci.getType(t);out.push(nameFix(new File([b],'image.png',{type:b.type}),out.length))}else if(t==='text/plain'&&!text)text=await (await ci.getType(t)).text()}
    if(out.length){const n=await sendFiles(out);toast('Sent '+n+' image'+(n>1?'s':''))}else if(text.trim()){if(await sendText(text))toast('Clipboard sent')}else toast('Clipboard is empty');return}catch{}
  try{const t=await navigator.clipboard.readText();if(!t.trim())return toast('Clipboard is empty');if(await sendText(t))toast('Clipboard sent');return}catch{}
  toast('Your browser blocks clipboard access — long-press the box and Paste');compB.ta.focus();go('send')};
['#pick2','#photos','#cam'].forEach(s=>$(s).onchange=async e=>{const fs=[...e.target.files];e.target.value='';if(!fs.length)return;const n=await sendFiles(fs.map(nameFix));if(n)toast('Sent '+n+' file'+(n>1?'s':''))});

// window-wide drag & drop + paste
const ovEl=$('#ov');let dc=0;
function ov(on){ovEl.classList.toggle('show',on);if(!on)dc=0}
const hasFiles=e=>[...(e.dataTransfer?.types||[])].includes('Files');
addEventListener('dragenter',e=>{if(!hasFiles(e))return;dc++;$('#ovT').textContent=tab==='convert'?'Drop to convert':'Drop to send';$('#ovS').textContent=tab==='convert'?'Pick a target format next':'Files go straight to your other device';ov(true)});
addEventListener('dragleave',e=>{if(!hasFiles(e))return;if(--dc<=0)ov(false)});
addEventListener('dragover',e=>{if(hasFiles(e))e.preventDefault()});
addEventListener('drop',async e=>{if(!hasFiles(e))return;e.preventDefault();ov(false);const fs=[...e.dataTransfer.files];if(!fs.length)return;
  if(tab==='convert')convertBatch(fs);else{const n=await sendFiles(fs);if(n)toast('Sent '+n+' file'+(n>1?'s':''))}});
addEventListener('paste',async e=>{const t=e.target;if(t&&(t.tagName==='TEXTAREA'||t.tagName==='INPUT'))return;const fs=filesFrom(e.clipboardData);if(!fs.length)return;e.preventDefault();
  if(tab==='convert')convertBatch(fs);else{const n=await sendFiles(fs);if(n)toast('Sent '+n+' pasted file'+(n>1?'s':''))}});
addEventListener('keydown',e=>{if(e.key==='/'&&!/INPUT|TEXTAREA/.test(document.activeElement.tagName)&&tab==='inbox'){e.preventDefault();$('#q').focus()}});

// phone: offer the newest PC-copied text as a one-tap copy (iOS won't let a web page write the clipboard in the background)
function clipBar(){
  let bar=$('#cbar');
  const it=isLocal?null:items.find(i=>i.from==='laptop'&&i.kind!=='file');
  let seenT=0;try{seenT=+localStorage.getItem('clipseen')||0}catch{}
  if(!it||it.time<=seenT){if(bar)bar.remove();return}
  if(!bar){bar=document.createElement('div');bar.id='cbar';bar.className='card row';bar.style.cssText='padding:10px 12px;border-color:var(--acc);animation:rise .3s';
    bar.innerHTML=`<span class="logo" style="width:34px;height:34px">${ICON('clip')}</span><div style="flex:1;min-width:0"><small style="color:var(--mut)">Copied on your PC</small><div class="ti" id="cbt"></div></div><button class="btn sm" id="cbc">Copy</button><button class="icon-btn" id="cbx" aria-label="Dismiss">${ICON('x')}</button>`;
    $('#tab-inbox .ph').after(bar);
    $('#cbc').onclick=async()=>{await copyText(bar.dataset.txt)?toast('Copied'):toast('Copy failed','err');dismiss()};
    $('#cbx').onclick=()=>dismiss();
    const dismiss=()=>{try{localStorage.setItem('clipseen',bar.dataset.t)}catch{}bar.remove()}}
  bar.dataset.t=it.time;bar.dataset.txt=it.text;$('#cbt').textContent=it.text.slice(0,90)}

// ---- convert tab ----
function newJob(list,msg){
  const job=document.createElement('div');job.className='card job';const one=list.length===1;
  job.innerHTML=`<div class="hd">${one?fileTile(list[0].name,42):`<div class="ftile" style="--c:#6366f1;width:42px;height:42px">${list.length}</div>`}<b>${one?esc(list[0].name):list.length+' files'}</b></div><div class="st">${esc(msg)}</div><div class="pg"><i></i></div><div class="tiles"></div><div class="chips"></div><div class="res"></div>`;
  $('#jobs').prepend(job);return {job,st:job.querySelector('.st'),pg:job.querySelector('.pg')}}
async function convertBatch(files){
  if(!files.length)return;
  const ui=newJob(files,'Uploading…');
  const its=(await uploadAll(files)).filter(Boolean);
  ui.pg.remove();
  if(!its.length){ui.st.textContent='Upload failed';return}
  convertIts(its,ui)}
// files handed over from Explorer (right-click → Convert with Instalink)
async function fetchStage(){
  if(!isLocal)return;let s;try{s=await (await api('/api/stage')).json()}catch{return}
  if(!s.length)return;go('convert');const ui=newJob(s,'Loading…');ui.pg.remove();convertIts(s,ui)}
async function convertIts(its,{job,st}){
  const tl=job.querySelector('.tiles'),box=job.querySelector('.chips'),res=job.querySelector('.res');
  const lists=await Promise.all(its.map(i=>fetchOps(i.id)));
  const key=o=>o.op+'|'+(o.arg||'');
  let ops=lists[0].filter(o=>lists.every(l=>l.some(x=>key(x)===key(o))));
  if(its.length===1)ops=withCrop(ops,its[0].name);
  if(!ops.length){st.textContent='No conversions in common for these files.';return}
  st.textContent=its.length>1?`Convert all ${its.length} files to…`:'Convert to…';
  const done=[];
  const show=()=>{res.innerHTML=done.map((r,k)=>`<div class="rr" style="animation-delay:${k*40}ms">${ICON('check')}<a href="${fileUrl(r)}" download="${esc(r.name)}">${esc(r.name)}</a><small>${sz(r.size)}</small>${canShare?`<button class="icon-btn" data-rs="${r.id}" title="Save / Share">${ICON('share')}</button>`:''}<button class="icon-btn" data-rc="${r.id}" title="${isLocal?'Copy to clipboard':'Copy'}">${ICON('copy')}</button></div>`).join('')
    +(done.length>1?`<button class="btn sec sm" id="zipall" style="justify-self:start">${ICON('download')}Download all as ZIP</button>`:'');
    res.querySelectorAll('[data-rc]').forEach(b=>b.onclick=()=>copyItem(items.find(i=>i.id===b.dataset.rc)||done.find(i=>i.id===b.dataset.rc)));
    res.querySelectorAll('[data-rs]').forEach(b=>b.onclick=()=>shareItem(done.find(i=>i.id===b.dataset.rs)));
    const zb=res.querySelector('#zipall');if(zb)zb.onclick=async()=>{const z=await runTool('conv',done.map(r=>r.id).join(','),'zip',{quiet:true});if(z){if(canShare)return shareItem(z);const a=document.createElement('a');a.href=fileUrl(z);a.download=z.name;a.click()}}};
  ops.forEach((o,k)=>{const b=document.createElement('button');
    if(o.kind==='fmt'){b.className='tile';b.style.setProperty('--c',colorOf(o.arg));b.style.setProperty('--d',k*25+'ms');b.textContent=o.label+(o.needs?' ⚠':'')}
    else{b.className='chip'+(o.kind==='preset'||o.op==='crop'?' pre':'');b.innerHTML=(o.kind==='preset'?ICON('sparkle'):o.op==='crop'?ICON('crop'):'')+esc(o.label)+(o.needs?' ⚠':'')}
    b.title=o.needs?'Needs FFmpeg':'';
    b.onclick=async()=>{
      if(o.needs){toast('Install FFmpeg first (Devices tab on the PC)','err');return}
      if(o.op==='crop'){openCrop(its[0].id);return}
      let arg=o.arg||'';if(o.prompt){const v=await askArg(o);if(v===null)return;arg=v}
      job.querySelectorAll('button').forEach(x=>x.disabled=true);
      const multi=o.arg==='zip'&&its.length>1?[its.map(i=>i.id).join(',')]:its.map(i=>i.id);
      const p=document.createElement('div');p.className='pg';p.innerHTML='<i></i>';st.after(p);
      for(let n=0;n<multi.length;n++){st.textContent=`Converting ${n+1} of ${multi.length}…`;p.firstChild.style.width=(n/multi.length*100)+'%';
        const r=await runTool(o.op,multi[n],arg,{quiet:true});if(r)done.push(r);else toast('One file failed','err')}
      p.firstChild.style.width='100%';setTimeout(()=>p.remove(),400);
      st.textContent='Done — saved to your Inbox. Pick another format to convert again.';show();
      job.querySelectorAll('button').forEach(x=>x.disabled=false)};
    (o.kind==='fmt'?tl:box).appendChild(b)});
}
function askArg(o){return new Promise(res=>{
  openSheet(o.label.replace('…',''),`<p style="margin:0 0 10px;color:var(--mut)">${esc(o.prompt)}</p><input type="text" id="argIn" value="${esc(o.arg||'')}"><div class="row" style="margin-top:12px"><span class="sp"></span><button class="btn" id="argGo">Run</button></div>`);
  const inp=$('#argIn');inp.focus();inp.select();let v=null;const go=()=>{v=inp.value;sheet.close()};$('#argGo').onclick=go;inp.onkeydown=e=>{if(e.key==='Enter')go()};
  sheet.addEventListener('close',()=>res(v),{once:true})})}
function renderRecent(){
  const rc=items.filter(i=>i.conv).slice(0,6),el=$('#recent');el.classList.toggle('hide',!rc.length);
  el.innerHTML=rc.length?'<h3>Recent conversions</h3>'+rc.map(i=>`<div class="dev"><div class="lead" style="width:44px;height:44px">${isImg(i.name)?`<img src="${fileUrl(i)}" loading="lazy" decoding="async" alt="" data-a="x">`:fileTile(i.name)}</div><div style="flex:1;min-width:0"><div class="ti"><a href="${fileUrl(i)}" download="${esc(i.name)}">${esc(i.name)}</a></div><div class="sub">${sz(i.size)} · ${ago(i.time)}</div></div><button class="icon-btn" data-rcopy="${i.id}" title="Copy">${ICON('copy')}</button></div>`).join(''):'';
  el.querySelectorAll('[data-rcopy]').forEach(b=>b.onclick=()=>copyItem(items.find(i=>i.id===b.dataset.rcopy)))}
(()=>{const z=$('#cdrop');['dragover','dragenter'].forEach(v=>z.addEventListener(v,e=>{e.preventDefault();z.classList.add('over')}));['dragleave','drop'].forEach(v=>z.addEventListener(v,()=>z.classList.remove('over')));
  z.addEventListener('drop',e=>{e.preventDefault();e.stopPropagation();ov(false);convertBatch([...e.dataTransfer.files])});
  $('#cpick').onchange=e=>{const fs=[...e.target.files];e.target.value='';convertBatch(fs)}})();

// ---- notes ----
function renderNotes(){
  $('#nlist').innerHTML=notes.length?notes.map((n,k)=>`<button class="nl ${cur&&cur.id===n.id?'on':''}" data-id="${n.id}" style="animation-delay:${Math.min(k,8)*30}ms"><b>${esc(n.title||'Untitled')}</b><small>${esc((n.body||'').replace(/\s+/g,' ').slice(0,60)||'No content')} · ${ago(n.updated)}</small></button>`).join(''):`<div class="empty"><div class="big">${ICON('note')}</div><b>No notes yet</b><span>Tap New note to start.</span></div>`}
$('#nlist').onclick=e=>{const el=e.target.closest('.nl');if(!el)return;openNote(notes.find(n=>n.id===el.dataset.id))};
function openNote(n){cur=n;dirty=false;$('#ned').classList.remove('hide');$('#notesbox').classList.add('edit');$('#ntitle').value=n.title;$('#nbody').value=n.body;$('#nstat').textContent='';renderNotes()}
function closeNote(){cur=null;$('#ned').classList.add('hide');$('#notesbox').classList.remove('edit');renderNotes()}
$('#back').onclick=closeNote;
$('#ncopy').onclick=async()=>{await copyText($('#nbody').value)?toast('Note copied'):toast('Copy failed','err')};
$('#newnote').onclick=async()=>{const r=await api('/api/notes/save',{method:'POST',body:JSON.stringify({title:'New note',body:'',base:0})});const n=await r.json();if(!notes.find(x=>x.id===n.id))notes.unshift(n);openNote(n);$('#ntitle').focus();$('#ntitle').select()};
const pendingGet=()=>{try{return JSON.parse(localStorage.getItem('pend')||'{}')}catch{return{}}};
const pendingSet=p=>{try{localStorage.setItem('pend',JSON.stringify(p))}catch{}};
async function flushPending(){const p=pendingGet();for(const id of Object.keys(p)){try{const r=await api('/api/notes/save',{method:'POST',body:JSON.stringify(p[id])});if(r.ok){const q=pendingGet();delete q[id];pendingSet(q)}}catch{}}}
async function saveNote(){
  if(!cur)return;const req={id:cur.id,title:$('#ntitle').value,body:$('#nbody').value,base:cur.version};
  let r;try{r=await api('/api/notes/save',{method:'POST',body:JSON.stringify(req)});if(!r.ok)throw 0}
  catch{const p=pendingGet();p[cur.id]=req;pendingSet(p);$('#nstat').textContent='Offline — will sync when reconnected';return}
  const n=await r.json();dirty=false;
  if(n.id!==cur.id){notes=notes.filter(x=>x.id!==n.id);notes.unshift(n);openNote(n);$('#nstat').textContent='Edited elsewhere — saved as a conflict copy'}
  else{cur=n;const i=notes.findIndex(x=>x.id===n.id);notes[i]=n;$('#nstat').textContent='Saved';renderNotes()}
}
['#ntitle','#nbody'].forEach(s=>$(s).oninput=()=>{dirty=true;$('#nstat').textContent='Typing…';clearTimeout(timer);timer=setTimeout(saveNote,600)});
$('#nbody').addEventListener('paste',e=>{const fs=filesFrom(e.clipboardData);if(fs.length){e.preventDefault();sendFiles(fs).then(n=>n&&toast('Image sent to your Inbox (notes are text-only)'))}});
$('#ndel').onclick=async()=>{if(cur&&confirm('Delete this note?')){await api('/api/notes/delete?id='+cur.id)}};

// ---- devices ----
function renderDevices(d){const e=Object.entries(d);$('#devs').innerHTML=e.length?e.map(([t,n])=>`<div class="dev"><div class="av">${ICON(/laptop|pc|desktop/i.test(n)?'laptop':'phone')}</div><div style="flex:1;min-width:0"><b>${esc(n)}</b><div class="sub">…${t.slice(-4)}</div></div>${isLocal?`<button class="btn dng sm" data-rev="${t}">Revoke</button>`:''}</div>`).join(''):'<p>No phones paired yet.</p>'}
$('#devs').onclick=async e=>{const t=e.target.dataset.rev;if(t&&confirm('Revoke this device?')){await api('/api/revoke?token='+t);init()}};
async function newQR(){const r=await api('/api/pair/new');const{url}=await r.json();$('#qr').src='/api/pair/qr?u='+encodeURIComponent(url)}
$('#newqr').onclick=newQR;
document.addEventListener('click',async e=>{const b=e.target.closest('[data-copyel]');if(!b)return;const ok=await copyText($('#'+b.dataset.copyel).textContent);b.innerHTML=ICON(ok?'check':'x');setTimeout(()=>b.innerHTML=ICON('copy'),1200);toast(ok?'Copied':'Copy failed',ok?'':'err')});
async function loadSettings(){
  const s=await (await api('/api/settings')).json();
  $('#sFiles').value=s.filesDir;$('#sWatch').value=s.watchDir;$('#sOpen').checked=s.autoOpen;$('#sClip').checked=s.clipSync;$('#sJpg').checked=s.autoJpg;
  $('#ffst').textContent=ffmpeg?'Installed ✓ — video & audio tools enabled':'Not installed — needed for video & audio tools';$('#ffinst').classList.toggle('hide',ffmpeg)}
const RULE_ACTIONS=[['conv|jpg','Images → JPG'],['conv|png','Images → PNG'],['conv|webp','Images → WebP'],['conv|pdf','Images → PDF'],['img-compress|','Compress images'],['pdf-compress|','Compress PDFs'],['conv|mp4','Video → MP4 (FFmpeg)'],['conv|mp3','Audio/video → MP3 (FFmpeg)']];
let presetActs=[];
async function loadAuto(){
  const s=await (await api('/api/settings')).json();
  try{presetActs=await (await api('/api/presets')).json()}catch{presetActs=[]}
  const acts=[...RULE_ACTIONS,...presetActs.map(p=>[p.key,'Preset: '+p.label])];
  const cur=$('#rAct').value;$('#rAct').innerHTML=acts.map(([k,l])=>`<option value="${esc(k)}">${esc(l)}</option>`).join('');if(cur)$('#rAct').value=cur;
  const custom=s.presets||[];
  $('#plist').innerHTML=custom.length?custom.map((p,i)=>`<div class="li"><div><b>${esc(p.name)}</b><small>${p.kind==='video'?`Video · max ${p.max}p · CRF ${p.quality}`:`Image · ${esc(p.fmt)}${p.max?' · max '+p.max+'px':''}${p.quality?' · quality '+p.quality:''}`}</small></div><button class="icon-btn d" data-pdel="${i}" aria-label="Delete">${ICON('trash')}</button></div>`).join(''):'<p style="margin-top:8px">No custom presets yet.</p>';
  const label=k=>(acts.find(a=>a[0]===k)||[k,k])[1];
  const rules=s.rules||[];
  $('#rlist').innerHTML=rules.length?rules.map((r,i)=>`<div class="li"><label class="sw"><input type="checkbox" data-ron="${i}" ${r.on?'checked':''}><span></span></label><div><b>${esc(label(r.action))}${r.sendPhone?' → phone':''}</b><small>${esc(r.folder)}</small></div><button class="icon-btn" data-ropen="${i}" aria-label="Open folder">${ICON('folder')}</button><button class="icon-btn d" data-rdel="${i}" aria-label="Remove">${ICON('trash')}</button></div>`).join(''):'<p style="margin-top:8px">No auto-convert folders yet.</p>';
  window._s=s}
async function patchSettings(o){await api('/api/settings',{method:'POST',body:JSON.stringify(o)});await loadAuto()}
$('#pKind').onchange=()=>{const v=$('#pKind').value==='video';$('#pFmt').classList.toggle('hide',v);$('#pMax').placeholder=v?'Max height':'Max px';$('#pQ').placeholder=v?'CRF 18–40':'Quality';$('#pHint').textContent=v?'Video: max height in px, CRF (lower = better quality, bigger file)':'Image: longest side in px, JPEG quality 1–100'};
$('#pAdd').onclick=async()=>{const name=$('#pName').value.trim(),kind=$('#pKind').value,max=+$('#pMax').value||0,q=+$('#pQ').value||0;
  if(!name)return toast('Give the preset a name','err');if(kind==='video'&&!max)return toast('Set a max height','err');
  await patchSettings({presets:[...(window._s.presets||[]),{name,kind,fmt:kind==='video'?'mp4':$('#pFmt').value,max,quality:q}]});$('#pName').value=$('#pMax').value=$('#pQ').value='';toast('Preset added')};
$('#plist').onclick=async e=>{const i=e.target.closest('[data-pdel]');if(!i)return;const a=[...(window._s.presets||[])];a.splice(+i.dataset.pdel,1);await patchSettings({presets:a});toast('Removed')};
$('#rAdd').onclick=async()=>{const action=$('#rAct').value,lab=$('#rAct').selectedOptions[0].textContent.replace(/[^\w ]+/g,'').trim();
  let folder=$('#rFolder').value.trim();if(!folder){const base=($('#sWatch').value||'').replace(/[\\/][^\\/]*$/,'');folder=(base||'C:\\Instalink')+'\\Auto - '+lab}
  await patchSettings({rules:[...(window._s.rules||[]),{id:'',folder,action,sendPhone:$('#rSend').checked,on:true}]});$('#rFolder').value='';toast('Folder ready — drop files into it');};
$('#rlist').onclick=async e=>{const d=e.target.closest('[data-rdel]'),o=e.target.closest('[data-ropen]'),t=e.target.closest('[data-ron]');
  const a=[...(window._s.rules||[])];
  if(d){a.splice(+d.dataset.rdel,1);await patchSettings({rules:a});toast('Removed')}
  else if(o){await api('/api/openfolder?path='+encodeURIComponent(a[+o.dataset.ropen].folder))}
  else if(t){a[+t.dataset.ron].on=t.checked;await patchSettings({rules:a})}};
$('#sShell').onchange=async e=>{const r=await api('/api/shell?on='+(e.target.checked?1:0),{method:'POST'});const j=await r.json();e.target.checked=j.on;toast(j.on?'Added to the Explorer right-click menu':'Removed from Explorer')};
async function saveSettings(){await api('/api/settings',{method:'POST',body:JSON.stringify({filesDir:$('#sFiles').value.trim(),watchDir:$('#sWatch').value.trim(),autoOpen:$('#sOpen').checked,clipSync:$('#sClip').checked,autoJpg:$('#sJpg').checked})});toast('Saved')}
['#sFiles','#sWatch','#sOpen','#sClip','#sJpg'].forEach(x=>$(x).onchange=saveSettings);
$('#oFiles').onclick=()=>api('/api/openfolder');$('#oWatch').onclick=()=>api('/api/openfolder?which=watch');
$('#ffinst').onclick=async e=>{const b=e.currentTarget;b.disabled=true;b.textContent='Downloading…';const r=await api('/api/tools/ffmpeg-install',{method:'POST'});
  if(r.ok){ffmpeg=true;loadSettings();toast('FFmpeg installed')}else{b.disabled=false;b.textContent='Install (~100 MB)';toast('Failed: '+await r.text(),'err')}};
init();
