"use strict";
const CFG = JSON.parse(document.getElementById("app-config").textContent);
const BASE = CFG.basePath || "";
const $ = (sel, root=document) => root.querySelector(sel);
const $$ = (sel, root=document) => [...root.querySelectorAll(sel)];

/* ---------------- icons (inline SVG, no external assets) ---------------- */
const ICONS = {
  folder:'<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>',
  file:'<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/>',
  image:'<rect x="3" y="4" width="18" height="16" rx="2"/><circle cx="9" cy="10" r="2"/><path d="m4 18 5-5 3 3 4-4 4 4"/>',
  video:'<rect x="3" y="5" width="18" height="14" rx="2"/><path d="m10 9 5 3-5 3z"/>',
  audio:'<path d="M9 18V6l10-2v11"/><circle cx="6" cy="18" r="3"/><circle cx="16" cy="15" r="3"/>',
  pdf:'<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 17v-4h2a1.8 1.8 0 0 1 0 3.6H9"/>',
  text:'<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5"/><path d="M9 13h6M9 17h6"/>',
  archive:'<rect x="3" y="4" width="18" height="5" rx="1"/><path d="M5 9v10a1 1 0 0 0 1 1h12a1 1 0 0 0 1-1V9"/><path d="M10 13h4"/>',
  upload:'<path d="M12 16V4m0 0 4 4m-4-4L8 8"/><path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>',
  download:'<path d="M12 4v12m0 0 4-4m-4 4-4-4"/><path d="M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3"/>',
  trash:'<path d="M4 7h16M9 7V5a1 1 0 0 1 1-1h4a1 1 0 0 1 1 1v2m3 0-1 13a1 1 0 0 1-1 1H8a1 1 0 0 1-1-1L6 7"/><path d="M10 11v6M14 11v6"/>',
  edit:'<path d="M16.5 4.5a2.1 2.1 0 0 1 3 3L8 19l-4 1 1-4z"/>',
  rename:'<rect x="3" y="5" width="18" height="14" rx="2"/><path d="M10 9v6M8 9h4M8 15h4M15.5 9.5h3M15.5 14.5h3"/>',
  eye:'<path d="M2 12s3.5-6 10-6 10 6 10 6-3.5 6-10 6S2 12 2 12z"/><circle cx="12" cy="12" r="3"/>',
  plus:'<path d="M12 5v14M5 12h14"/>',
  folderPlus:'<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M12 11v6M9 14h6"/>',
  filePlus:'<path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z"/><path d="M14 3v5h5M12 12v6M9 15h6"/>',
  refresh:'<path d="M20 12a8 8 0 1 1-2.3-5.6M20 3v5h-5"/>',
  search:'<circle cx="11" cy="11" r="7"/><path d="m20 20-3.5-3.5"/>',
  x:'<path d="M6 6l12 12M18 6L6 18"/>',
  check:'<path d="m4 12.5 5 5L20 6.5"/>',
  logout:'<path d="M9 21H6a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3"/><path d="m16 17 5-5-5-5M21 12H9"/>',
  sun:'<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.9 4.9l1.4 1.4m11.4 11.4 1.4 1.4M2 12h2m16 0h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/>',
  moon:'<path d="M20 14.5A8.5 8.5 0 1 1 9.5 4a7 7 0 0 0 10.5 10.5z"/>',
  grid:'<rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><rect x="13" y="13" width="7" height="7" rx="1.5"/>',
  list:'<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4.5" cy="6" r="1" fill="currentColor"/><circle cx="4.5" cy="12" r="1" fill="currentColor"/><circle cx="4.5" cy="18" r="1" fill="currentColor"/>',
  chevron:'<path d="m9 6 6 6-6 6"/>',
  home:'<path d="m3 11 9-8 9 8"/><path d="M5 9.5V21h14V9.5"/>',
  more:'<circle cx="12" cy="5" r="1.4" fill="currentColor"/><circle cx="12" cy="12" r="1.4" fill="currentColor"/><circle cx="12" cy="19" r="1.4" fill="currentColor"/>',
  scissors:'<circle cx="6" cy="6" r="3"/><circle cx="6" cy="18" r="3"/><path d="M8.5 8.5 20 20M8.5 15.5 20 4"/>',
  copy:'<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>',
  paste:'<rect x="6" y="4" width="12" height="17" rx="2"/><path d="M9 4a3 3 0 0 1 6 0M9 12h6M9 16h4"/>',
  info:'<circle cx="12" cy="12" r="9"/><path d="M12 11v5"/><circle cx="12" cy="8" r=".6" fill="currentColor"/>',
  package:'<path d="m12 3 8 4.5v9L12 21l-8-4.5v-9z"/><path d="M4 7.5 12 12l8-4.5M12 12v9"/>',
  extract:'<path d="m12 3 8 4.5v9L12 21l-8-4.5v-9z"/><path d="M4 7.5 12 12l8-4.5M12 17v-6m0 0-2.5 2.5M12 11l2.5 2.5"/>',
  clock:'<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 2"/>',
  hardDrive:'<ellipse cx="12" cy="6" rx="8" ry="3"/><path d="M4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6"/><path d="M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3"/>',
  lock:'<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V8a4 4 0 0 1 8 0v3"/>',
  link:'<path d="M10 14a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 10a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1.7-1.7"/>',
  save:'<path d="M5 3h11l5 5v13H5z"/><path d="M8 3v5h8V3M8 21v-7h8v7"/>',
};
function icon(name){ return `<svg class="ic" viewBox="0 0 24 24" aria-hidden="true">${ICONS[name]||ICONS.file}</svg>`; }
function kindIcon(kind){
  return {dir:"folder",image:"image",video:"video",audio:"audio",pdf:"pdf",text:"text",archive:"archive"}[kind]||"file";
}

/* ---------------- helpers ---------------- */
function esc(s){ return String(s??"").replace(/[&<>"']/g,c=>({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c])); }
function formatBytes(n){
  if(n==null||n<0) return "—";
  if(n<1024) return n+" B";
  const units=["KB","MB","GB","TB","PB"]; let v=n;
  for(const u of units){ v/=1024; if(v<1024) return (v>=100?v.toFixed(0):v.toFixed(1))+" "+u; }
  return v.toFixed(1)+" EB";
}
function formatTime(iso){
  if(!iso) return "—";
  const d=new Date(iso); if(isNaN(d)) return iso;
  const p=n=>String(n).padStart(2,"0");
  return `${d.getFullYear()}-${p(d.getMonth()+1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`;
}
function typeLabel(e){
  if(e.is_dir) return "文件夹";
  return e.ext ? e.ext.toUpperCase()+" 文件" : "文件";
}
function parentOf(p){ if(!p||p===".") return "."; const i=p.lastIndexOf("/"); return i<0?".":p.slice(0,i); }
function baseOf(p){ const i=p.lastIndexOf("/"); return i<0?p:p.slice(i+1); }
function toast(msg,type="ok"){
  const t=document.createElement("div");
  t.className="toast "+type;
  t.innerHTML=`<span>${icon(type==="err"?"x":type==="info"?"info":"check")}</span><span>${esc(msg)}</span>`;
  $("#toast-root").appendChild(t);
  setTimeout(()=>{ t.style.opacity="0"; t.style.transition="opacity .3s"; setTimeout(()=>t.remove(),320); }, type==="err"?5200:3400);
}
async function api(path,opts={}){
  const headers={...(opts.headers||{})};
  if(opts.body && typeof opts.body==="object"){ headers["Content-Type"]="application/json"; opts.body=JSON.stringify(opts.body); }
  if(opts.method && opts.method!=="GET") headers["X-CSRF-Token"]=CFG.csrfToken;
  const res=await fetch(BASE+path,{...opts,headers,credentials:"same-origin"});
  let data=null;
  try{ data=await res.json(); }catch{}
  if(!res.ok){
    if(res.status===403 && CFG.authenticated && !path.includes("/login")){
      toast("会话已过期，请重新登录","err");
      setTimeout(()=>location.reload(),900);
    }
    throw new Error((data&&data.error)||(`请求失败（HTTP ${res.status}）`));
  }
  return data;
}
function downloadURL(p){ return `${BASE}/api/download?path=${encodeURIComponent(p)}`; }
function previewURL(p){ return `${BASE}/api/preview?path=${encodeURIComponent(p)}`; }

/* ---------------- theme ---------------- */
function initTheme(){
  const saved=localStorage.getItem("wfm-theme");
  const dark=saved?saved==="dark":matchMedia("(prefers-color-scheme: dark)").matches;
  document.documentElement.dataset.theme=dark?"dark":"light";
}
function toggleTheme(){
  const next=document.documentElement.dataset.theme==="dark"?"light":"dark";
  document.documentElement.dataset.theme=next;
  localStorage.setItem("wfm-theme",next);
  $$("[data-theme-icon]").forEach(el=>el.innerHTML=icon(next==="dark"?"sun":"moon"));
}
initTheme();
$$("[data-icon]").forEach(el=>el.innerHTML=icon(el.dataset.icon));

/* ---------------- login ---------------- */
function renderLogin(){
  document.title="登录 · 文件管理";
  $("#app").innerHTML=`
  <div class="login-wrap">
    <div class="login-card">
      <div class="login-logo">${icon("folder")}</div>
      <h1>文件管理</h1>
      <span class="login-badge">未认证，请登录</span>
      <form class="login-form" id="login-form" method="post">
        <div class="login-error" id="login-error"></div>
        <div class="field"><label for="login-user">用户名</label>
          <input id="login-user" name="username" autocomplete="username" required autofocus></div>
        <div class="field"><label for="login-pass">密码</label>
          <input id="login-pass" name="password" type="password" autocomplete="current-password" required></div>
        <button class="btn primary block" type="submit" id="login-btn">${icon("lock")} 登录</button>
      </form>
    </div>
  </div>`;
  $("#login-form").addEventListener("submit",async e=>{
    e.preventDefault();
    const btn=$("#login-btn"), err=$("#login-error");
    btn.disabled=true; err.classList.remove("show");
    try{
      await api("/api/login",{method:"POST",body:{
        username:$("#login-user").value.trim(), password:$("#login-pass").value}});
      // SPA fetch login gives Chrome no form navigation to hang its
      // save-password prompt on; ask explicitly via Credential
      // Management (secure contexts only, silently skipped elsewhere).
      try{
        if(window.PasswordCredential && navigator.credentials)
          await navigator.credentials.store(new PasswordCredential($("#login-form")));
      }catch(_){/* user declined or unsupported: just continue */}
      location.reload();
    }catch(ex){
      err.textContent=ex.message; err.classList.add("show"); btn.disabled=false;
      $("#login-pass").select();
    }
  });
}

/* ---------------- state ---------------- */
const state={
  path:".", entries:[], totalSize:0,
  selected:new Set(), lastClicked:-1,
  sort:localStorage.getItem("wfm-sort")||"name",
  order:localStorage.getItem("wfm-order")||"asc",
  view:localStorage.getItem("wfm-view")||"list",
  filter:"", search:null, // {query, entries, truncated}
  clipboard:null, // {mode:"cut"|"copy", paths:[...]}
  loading:false,
};
function visibleEntries(){
  let list=state.search?state.search.entries:state.entries;
  if(state.filter && !state.search){
    const q=state.filter.toLowerCase();
    list=list.filter(e=>e.name.toLowerCase().includes(q));
  }
  return list;
}
function entryByPath(p){
  return (state.search?state.search.entries:state.entries).find(e=>e.path===p)
      || state.entries.find(e=>e.path===p);
}

/* ---------------- app shell ---------------- */
function renderApp(){
  document.title="文件管理";
  $("#app").innerHTML=`
  <div class="layout">
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-logo">${icon("folder")}</div>
        <div><div class="brand-name">文件管理</div><div class="brand-sub">${esc(CFG.rootName)}</div></div>
      </div>
      <button class="nav-item active" data-nav="root">${icon("home")} 全部文件</button>
      <button class="nav-item" data-nav="recent">${icon("clock")} 最近修改</button>
      <button class="nav-item" data-nav="large">${icon("hardDrive")} 大文件优先</button>
      <div class="side-label">当前目录</div>
      <div class="side-path" id="side-path">/</div>
      <div class="side-label">快捷键</div>
      <div class="side-path">Ctrl+K 搜索 · F2 重命名<br>Ctrl+X/C/V 剪切/复制/粘贴<br>Delete 删除 · Esc 关闭弹窗<br>拖拽文件或文件夹到页面上传</div>
      <div class="sidebar-spacer"></div>
      <div class="user-card">
        <div class="avatar">${esc((CFG.username||"A").slice(0,1).toUpperCase())}</div>
        <div class="user-meta"><div class="user-name">${esc(CFG.username)}</div><div class="user-role">管理员</div></div>
        <button class="icon-btn" data-action="logout" title="退出登录">${icon("logout")}</button>
      </div>
    </aside>
    <main class="main">
      <div class="topbar">
        <nav class="crumbs" id="crumbs"></nav>
        <div class="search-box">${icon("search")}
          <input id="search-input" type="search" placeholder="筛选当前目录，回车递归搜索…" title="输入即筛选当前目录；按回车从当前目录向下递归搜索文件名（Ctrl+K）">
        </div>
        <button class="icon-btn" data-action="theme" title="切换深浅色"><span data-theme-icon>${icon(document.documentElement.dataset.theme==="dark"?"sun":"moon")}</span></button>
        <button class="icon-btn" data-action="logout" title="退出登录">${icon("logout")}</button>
      </div>

      <div class="toolbar">
        <button class="btn primary" data-action="upload-files">${icon("upload")}<span>上传文件</span></button>
        <button class="btn" data-action="upload-folder">${icon("folderPlus")}<span>上传文件夹</span></button>
        <div class="sep"></div>
        <button class="btn" data-action="new-file">${icon("filePlus")}<span>新建文件</span></button>
        <button class="btn" data-action="new-folder">${icon("folderPlus")}<span>新建文件夹</span></button>
        <button class="btn" data-action="paste" id="paste-btn" disabled>${icon("paste")}<span>粘贴</span></button>
        <div class="sep"></div>
        <button class="btn" data-action="download-selected" id="dl-btn" disabled>${icon("download")}<span>打包下载</span></button>
        <button class="btn" data-action="compress-selected" id="zip-btn" disabled>${icon("package")}<span>压缩为 zip</span></button>
        <button class="btn danger" data-action="delete-selected" id="del-btn" disabled>${icon("trash")}<span>删除</span></button>
        <div style="flex:1"></div>
        <label class="modal-note" for="sort-select">排序</label>
        <select id="sort-select" title="排序方式">
          <option value="name-asc">名称 ↑</option>
          <option value="name-desc">名称 ↓</option>
          <option value="modified-desc">修改时间（新→旧）</option>
          <option value="modified-asc">修改时间（旧→新）</option>
          <option value="size-desc">大小（大→小）</option>
          <option value="size-asc">大小（小→大）</option>
          <option value="type-asc">类型 ↑</option>
          <option value="type-desc">类型 ↓</option>
        </select>
        <div class="view-toggle">
          <button data-action="view-list" title="列表视图">${icon("list")}</button>
          <button data-action="view-grid" title="网格视图">${icon("grid")}</button>
        </div>
        <button class="icon-btn" data-action="refresh" title="刷新">${icon("refresh")}</button>
      </div>

      <div class="paste-hint" id="paste-hint"></div>
      <div class="search-banner" id="search-banner"></div>
      <div class="stats" id="stats"></div>
      <section class="panel" id="file-panel"></section>
    </main>
  </div>
  <div class="selection-bar" id="selection-bar"></div>
  <div class="upload-panel" id="upload-panel">
    <h4><span id="upload-title">正在上传…</span>
      <button class="icon-btn" id="upload-cancel" title="取消上传">${icon("x")}</button></h4>
    <div class="upload-detail" id="upload-detail"></div>
    <div class="progress"><div id="upload-bar"></div></div>
    <div class="upload-detail" id="upload-pct"></div>
  </div>`;

  $("#sort-select").value=`${state.sort}-${state.order}`;
  if(!$("#sort-select").value) $("#sort-select").value="name-asc";
  $("#sort-select").addEventListener("change",e=>{
    const [s,o]=e.target.value.split("-"); setSort(s,o);
  });
  const search=$("#search-input");
  search.addEventListener("input",()=>{ state.filter=search.value.trim(); renderList(); });
  search.addEventListener("keydown",e=>{
    if(e.key==="Enter"){ e.preventDefault(); runSearch(search.value.trim()); }
    if(e.key==="Escape"){ search.value=""; state.filter=""; clearSearch(); }
  });
  $$("[data-nav]").forEach(btn=>btn.addEventListener("click",()=>{
    $$("[data-nav]").forEach(b=>b.classList.toggle("active",b===btn));
    if(btn.dataset.nav==="recent") setSort("modified","desc",false);
    if(btn.dataset.nav==="large") setSort("size","desc",false);
    if(btn.dataset.nav==="root") setSort("name","asc",false);
    navigate(".");
  }));
  document.addEventListener("click",onActionClick);
  document.addEventListener("keydown",onKeydown);
  window.addEventListener("popstate",()=>{
    const p=new URLSearchParams(location.search).get("path")||".";
    load(p,false);
  });
  setupDragDrop();
  $("#file-input").addEventListener("change",e=>{
    const items=[...e.target.files].map(f=>({file:f,relPath:f.name}));
    e.target.value="";
    if(items.length) startUpload(items,[]);
  });
  $("#folder-input").addEventListener("change",e=>{
    const items=[...e.target.files].map(f=>({file:f,relPath:f.webkitRelativePath||f.name}));
    e.target.value="";
    if(items.length) startUpload(items,dirsOf(items));
  });
  const initial=new URLSearchParams(location.search).get("path")||".";
  load(initial,false);
}

function setSort(sort,order,reload=true){
  state.sort=sort; state.order=order;
  localStorage.setItem("wfm-sort",sort); localStorage.setItem("wfm-order",order);
  const sel=$("#sort-select"); if(sel) sel.value=`${sort}-${order}`;
  if(reload) load(state.path,false);
}
function navigate(p){ load(p,true); }

async function load(p,push=true){
  state.loading=true; state.search=null; state.filter="";
  const si=$("#search-input"); if(si) si.value="";
  renderSearchBanner(); renderList();
  try{
    const data=await api(`/api/list?path=${encodeURIComponent(p)}&sort=${state.sort}&order=${state.order}`);
    state.path=data.path; state.entries=data.entries; state.totalSize=data.total_size;
    state.selected.clear(); state.lastClicked=-1;
    if(push){
      const url=BASE+"/" + (state.path==="."?"":`?path=${encodeURIComponent(state.path)}`);
      history.pushState(null,"",url);
    }
  }catch(ex){
    toast(ex.message,"err");
    if(p!=="."){ state.loading=false; return load(".",false); }
    state.entries=[];
  }
  state.loading=false;
  renderCrumbs(); renderList(); renderSelection();
}

async function runSearch(q){
  if(!q){ clearSearch(); return; }
  state.loading=true; renderList();
  try{
    const data=await api(`/api/search?q=${encodeURIComponent(q)}&path=${encodeURIComponent(state.path)}`);
    state.search=data; state.selected.clear();
  }catch(ex){ toast(ex.message,"err"); }
  state.loading=false;
  renderSearchBanner(); renderList(); renderSelection();
}
function clearSearch(){
  if(!state.search) return;
  state.search=null; state.selected.clear();
  renderSearchBanner(); renderList(); renderSelection();
}
function renderSearchBanner(){
  const el=$("#search-banner"); if(!el) return;
  if(!state.search){ el.classList.remove("show"); el.innerHTML=""; return; }
  el.classList.add("show");
  el.innerHTML=`${icon("search")}<span>在「${esc(state.path==="."?CFG.rootName:state.path)}」下递归搜索 “${esc(state.search.query)}”，共 ${state.search.entries.length} 个结果${state.search.truncated?"（已截断，只显示前 500 个）":""}</span>
    <span style="flex:1"></span><button class="btn sm" data-action="clear-search">退出搜索</button>`;
}

function renderCrumbs(){
  const parts=state.path==="."?[]:state.path.split("/");
  let html=`<button class="crumb ${parts.length?"":"current"}" data-crumb=".">${icon("home")} ${esc(CFG.rootName)}</button>`;
  let acc="";
  parts.forEach((part,i)=>{
    acc=acc?acc+"/"+part:part;
    html+=`<span class="crumb-sep">${icon("chevron")}</span>
      <button class="crumb ${i===parts.length-1?"current":""}" data-crumb="${esc(acc)}" title="${esc(acc)}">${esc(part)}</button>`;
  });
  $("#crumbs").innerHTML=html;
  $("#side-path").textContent="/"+(state.path==="."?"":state.path);
  $$("#crumbs [data-crumb]").forEach(b=>b.addEventListener("click",()=>navigate(b.dataset.crumb)));
}

function sortArrow(col){
  if(state.sort!==col) return "";
  return `<span class="arrow">${state.order==="asc"?"▲":"▼"}</span>`;
}
function renderList(){
  const panel=$("#file-panel"); if(!panel) return;
  const list=visibleEntries();
  const dirs=list.filter(e=>e.is_dir).length;
  $("#stats").innerHTML=state.loading?"加载中…":
    `<span>共 <b>${list.length}</b> 项（文件夹 ${dirs} · 文件 ${list.length-dirs}）</span>
     <span>本目录文件大小合计 <b>${formatBytes(state.search?list.reduce((s,e)=>s+Math.max(e.size,0),0):state.totalSize)}</b></span>
     ${state.selected.size?`<span>已选 <b>${state.selected.size}</b> 项</span>`:""}`;
  $$(".view-toggle button").forEach(b=>b.classList.toggle("active",
    b.dataset.action===(state.view==="grid"?"view-grid":"view-list")));

  if(state.loading){
    panel.innerHTML=`<div class="loading"><div class="spinner"></div>正在加载…</div>`; return;
  }
  if(!list.length){
    panel.innerHTML=`<div class="empty">
      <div class="file-icon kind-dir">${icon("folder")}</div>
      <h3>${state.search||state.filter?"没有匹配的项目":"这个目录是空的"}</h3>
      <p>${state.search||state.filter?"换个关键词试试":"拖拽文件或文件夹到页面任意位置即可上传"}</p>
      ${state.search||state.filter?"":`<button class="btn primary" data-action="upload-files">${icon("upload")} 上传文件</button>`}
    </div>`;
    return;
  }
  panel.innerHTML = state.view==="grid" ? gridHTML(list) : tableHTML(list);
  bindEntryEvents(panel);
}

function entryIconHTML(e){
  return `<span class="file-icon kind-${e.kind}">${icon(kindIcon(e.kind))}</span>`;
}
function rowActionsHTML(e){
  const btns=[];
  if(!e.is_dir && ["image","video","audio","pdf"].includes(e.kind))
    btns.push(`<button class="icon-btn hide-sm" data-entry-action="preview" title="在线预览">${icon("eye")}</button>`);
  if(!e.is_dir && e.kind==="text")
    btns.push(`<button class="icon-btn hide-sm" data-entry-action="edit" title="在线编辑">${icon("edit")}</button>`);
  if(!e.is_dir && e.kind==="archive")
    btns.push(`<button class="icon-btn hide-sm" data-entry-action="extract" title="在线解压">${icon("extract")}</button>`);
  btns.push(`<button class="icon-btn hide-sm" data-entry-action="download" title="${e.is_dir?"打包为 zip 下载":"下载"}">${icon("download")}</button>`);
  btns.push(`<button class="icon-btn hide-sm" data-entry-action="rename" title="重命名 (F2)">${icon("rename")}</button>`);
  btns.push(`<button class="icon-btn" data-entry-action="menu" title="更多操作">${icon("more")}</button>`);
  return `<span class="row-actions">${btns.join("")}</span>`;
}
function tableHTML(list){
  const allChecked=list.length&&list.every(e=>state.selected.has(e.path));
  const rows=list.map((e,i)=>`
    <tr data-path="${esc(e.path)}" data-index="${i}" class="${state.selected.has(e.path)?"selected":""}">
      <td class="col-check"><input type="checkbox" class="check" data-check ${state.selected.has(e.path)?"checked":""} aria-label="选择 ${esc(e.name)}"></td>
      <td><div class="file-cell">${entryIconHTML(e)}
        <div style="min-width:0">
          <button class="file-name" data-entry-action="open" title="${esc(e.path)}">${esc(e.name)}${e.is_symlink?' <span class="file-sub">(链接)</span>':""}</button>
          ${state.search?`<div class="file-sub">${esc(parentOf(e.path)==="."?CFG.rootName:parentOf(e.path))}</div>`:""}
        </div></div></td>
      <td class="col-type">${esc(typeLabel(e))}</td>
      <td class="col-size">${e.is_dir?"—":formatBytes(e.size)}</td>
      <td class="col-time">${formatTime(e.modified)}</td>
      <td class="col-actions">${rowActionsHTML(e)}</td>
    </tr>`).join("");
  return `<div style="overflow-x:auto"><table class="files">
    <thead><tr>
      <th class="col-check"><input type="checkbox" class="check" id="check-all" ${allChecked?"checked":""} aria-label="全选"></th>
      <th class="sortable" data-sort="name">名称${sortArrow("name")}</th>
      <th class="sortable col-type" data-sort="type">类型${sortArrow("type")}</th>
      <th class="sortable col-size" data-sort="size">大小${sortArrow("size")}</th>
      <th class="sortable col-time" data-sort="modified">修改时间${sortArrow("modified")}</th>
      <th class="col-actions">操作</th>
    </tr></thead><tbody>${rows}</tbody></table></div>`;
}
function gridHTML(list){
  return `<div class="grid">${list.map((e,i)=>`
    <div class="card ${state.selected.has(e.path)?"selected":""}" data-path="${esc(e.path)}" data-index="${i}">
      <input type="checkbox" class="check" data-check ${state.selected.has(e.path)?"checked":""} aria-label="选择 ${esc(e.name)}">
      <div class="card-thumb">${e.kind==="image"
        ? `<img loading="lazy" src="${previewURL(e.path)}" alt="${esc(e.name)}">`
        : entryIconHTML(e)}</div>
      <div class="card-name" title="${esc(e.path)}">${esc(e.name)}</div>
      <div class="card-meta">${e.is_dir?"文件夹":formatBytes(e.size)} · ${formatTime(e.modified)}</div>
    </div>`).join("")}</div>`;
}

function bindEntryEvents(panel){
  const checkAll=$("#check-all",panel);
  if(checkAll) checkAll.addEventListener("change",()=>{
    const list=visibleEntries();
    if(checkAll.checked) list.forEach(e=>state.selected.add(e.path));
    else list.forEach(e=>state.selected.delete(e.path));
    renderList(); renderSelection();
  });
  $$("th.sortable",panel).forEach(th=>th.addEventListener("click",()=>{
    const col=th.dataset.sort;
    if(state.sort===col) setSort(col,state.order==="asc"?"desc":"asc");
    else setSort(col,col==="name"||col==="type"?"asc":"desc");
  }));
  $$("[data-path]",panel).forEach(row=>{
    const p=row.dataset.path, idx=Number(row.dataset.index);
    const check=$("[data-check]",row);
    if(check) check.addEventListener("click",ev=>{
      ev.stopPropagation();
      toggleSelect(p,idx,ev.shiftKey,check.checked);
    });
    row.addEventListener("dblclick",ev=>{
      if(ev.target.closest("button,input")) return;
      openEntry(entryByPath(p));
    });
    row.addEventListener("contextmenu",ev=>{
      ev.preventDefault();
      if(!state.selected.has(p)){ state.selected=new Set([p]); renderList(); renderSelection(); }
      showContextMenu(ev.clientX,ev.clientY,entryByPath(p));
    });
    if(row.classList.contains("card")){
      row.addEventListener("click",ev=>{
        if(ev.target.closest("input")) return;
        toggleSelect(p,idx,ev.shiftKey,!state.selected.has(p));
      });
    }
    $$("[data-entry-action]",row).forEach(btn=>btn.addEventListener("click",ev=>{
      ev.stopPropagation();
      entryAction(btn.dataset.entryAction,entryByPath(p),btn);
    }));
  });
}
function toggleSelect(p,idx,shift,checked){
  const list=visibleEntries();
  if(shift && state.lastClicked>=0){
    const [a,b]=[Math.min(state.lastClicked,idx),Math.max(state.lastClicked,idx)];
    for(let i=a;i<=b;i++) checked?state.selected.add(list[i].path):state.selected.delete(list[i].path);
  }else{
    checked?state.selected.add(p):state.selected.delete(p);
  }
  state.lastClicked=idx;
  renderList(); renderSelection();
}
function renderSelection(){
  const n=state.selected.size;
  for(const id of ["dl-btn","zip-btn","del-btn"]){ const b=document.getElementById(id); if(b) b.disabled=!n; }
  const pasteBtn=$("#paste-btn"); if(pasteBtn) pasteBtn.disabled=!state.clipboard;
  const hint=$("#paste-hint");
  if(hint){
    if(state.clipboard){
      hint.classList.add("show");
      hint.innerHTML=`${icon(state.clipboard.mode==="cut"?"scissors":"copy")}
        <span>已${state.clipboard.mode==="cut"?"剪切":"复制"} ${state.clipboard.paths.length} 项，进入目标目录后点「粘贴」${state.clipboard.mode==="cut"?"移动":"复制"}到此处</span>
        <span style="flex:1"></span><button class="btn sm" data-action="cancel-clipboard">取消</button>`;
    }else{ hint.classList.remove("show"); hint.innerHTML=""; }
  }
  const bar=$("#selection-bar"); if(!bar) return;
  bar.classList.toggle("show",n>0);
  if(n){
    bar.innerHTML=`<span class="selection-count">已选 ${n} 项</span>
      <button class="btn sm" data-action="download-selected">${icon("download")} 打包下载</button>
      <button class="btn sm" data-action="cut-selected">${icon("scissors")} 剪切</button>
      <button class="btn sm" data-action="copy-selected">${icon("copy")} 复制</button>
      <button class="btn sm" data-action="compress-selected">${icon("package")} 压缩</button>
      <button class="btn sm danger" data-action="delete-selected">${icon("trash")} 删除</button>
      <button class="icon-btn" data-action="clear-selection" title="取消选择">${icon("x")}</button>`;
  }
}

/* ---------------- modals ---------------- */
function openModal({title,body,foot="",wide=false,full=false,onClose=null,onCloseRequest=null}){
  const root=$("#modal-root");
  const backdrop=document.createElement("div");
  backdrop.className="modal-backdrop";
  backdrop.innerHTML=`<div class="modal ${wide?"wide":""} ${full?"full":""}" role="dialog" aria-modal="true">
    <div class="modal-head"><h3>${title}</h3>
      <button class="icon-btn" data-close aria-label="关闭">${icon("x")}</button></div>
    <div class="modal-body">${body}</div>
    ${foot?`<div class="modal-foot">${foot}</div>`:""}
  </div>`;
  root.appendChild(backdrop);
  const close=()=>{ backdrop.remove(); document.removeEventListener("keydown",escHandler,true); if(onClose) onClose(); };
  const requestClose=()=>{ if(onCloseRequest) onCloseRequest(); else close(); };
  const escHandler=e=>{ if(e.key==="Escape"){ e.stopPropagation(); requestClose(); } };
  document.addEventListener("keydown",escHandler,true);
  backdrop.addEventListener("mousedown",e=>{ if(e.target===backdrop) requestClose(); });
  $("[data-close]",backdrop).addEventListener("click",requestClose);
  return {el:backdrop,close};
}
function promptName({title,label,initial="",placeholder="",submitText="确定",selectBase=false}){
  return new Promise(resolve=>{
    const m=openModal({title,
      body:`<form id="prompt-form"><div class="field"><label>${esc(label)}</label>
        <input id="prompt-input" value="${esc(initial)}" placeholder="${esc(placeholder)}" autocomplete="off"></div></form>`,
      foot:`<button class="btn" data-cancel>取消</button>
            <button class="btn primary" data-ok>${esc(submitText)}</button>`,
      onClose:()=>resolve(null)});
    const input=$("#prompt-input",m.el);
    input.focus();
    if(selectBase){
      const dot=initial.lastIndexOf(".");
      input.setSelectionRange(0,dot>0?dot:initial.length);
    }else input.select();
    const done=()=>{
      const v=input.value.trim();
      if(!v){ input.focus(); return; }
      if(/[\\/]/.test(v)){ toast("名称不能包含 / 或 \\","err"); return; }
      m.el.remove(); resolve(v);
    };
    $("[data-ok]",m.el).addEventListener("click",done);
    $("[data-cancel]",m.el).addEventListener("click",()=>m.close());
    $("#prompt-form",m.el).addEventListener("submit",e=>{ e.preventDefault(); done(); });
  });
}
function confirmModal({title,body,confirmText="确定",danger=false}){
  return new Promise(resolve=>{
    const m=openModal({title,body,
      foot:`<button class="btn" data-cancel>取消</button>
            <button class="btn ${danger?"danger-solid":"primary"}" data-ok>${esc(confirmText)}</button>`,
      onClose:()=>resolve(false)});
    $("[data-ok]",m.el).addEventListener("click",()=>{ m.el.remove(); resolve(true); });
    $("[data-cancel]",m.el).addEventListener("click",()=>m.close());
    $("[data-ok]",m.el).focus();
  });
}

/* ---------------- entry actions ---------------- */
function openEntry(e){
  if(!e) return;
  if(e.is_dir){ navigate(e.path); return; }
  if(["image","video","audio","pdf"].includes(e.kind)) return previewEntry(e);
  if(e.kind==="text") return editEntry(e);
  if(e.kind==="archive") return extractEntry(e);
  previewEntry(e);
}
function entryAction(action,e,btn){
  if(!e) return;
  switch(action){
    case "open": openEntry(e); break;
    case "preview": previewEntry(e); break;
    case "edit": editEntry(e); break;
    case "extract": extractEntry(e); break;
    case "download": downloadPaths([e]); break;
    case "rename": renameEntry(e); break;
    case "menu": {
      if(!state.selected.has(e.path)){ state.selected=new Set([e.path]); renderList(); renderSelection(); }
      const r=btn.getBoundingClientRect();
      showContextMenu(r.left,r.bottom+4,e);
      break;
    }
  }
}
function showContextMenu(x,y,e){
  closeContextMenu();
  const multi=state.selected.size>1;
  const items=[];
  if(!multi){
    items.push(["open",e.is_dir?"打开目录":e.kind==="text"?"打开编辑":"打开",e.is_dir?"folder":"eye"]);
    if(!e.is_dir&&["image","video","audio","pdf","text"].includes(e.kind))
      items.push(["preview","在线预览","eye"]);
    if(!e.is_dir&&e.kind==="text") items.push(["edit","在线编辑","edit"]);
    if(!e.is_dir&&e.kind==="archive") items.push(["extract","在线解压…","extract"]);
    items.push(["download",e.is_dir?"打包为 zip 下载":"下载","download"]);
    items.push(["-"]);
    items.push(["rename","重命名","rename"]);
    items.push(["duplicate","创建副本","copy"]);
  }else{
    items.push(["download-selected",`打包下载 ${state.selected.size} 项`,"download"]);
    items.push(["compress-selected","压缩为 zip（存到服务器）","package"]);
    items.push(["-"]);
  }
  items.push(["cut",multi?"剪切所选":"剪切","scissors"]);
  items.push(["copy",multi?"复制所选":"复制","copy"]);
  if(state.clipboard) items.push(["paste","粘贴到当前目录","paste"]);
  items.push(["-"]);
  if(!multi) items.push(["info","属性","info"]);
  items.push(["delete",multi?`删除所选 ${state.selected.size} 项`:"删除","trash","danger"]);
  const menu=document.createElement("div");
  menu.className="context-menu"; menu.id="context-menu";
  menu.innerHTML=items.map(([act,label,ic,cls])=>
    act==="-"?`<div class="menu-sep"></div>`
    :`<button data-menu="${act}" class="${cls||""}">${icon(ic)} ${esc(label)}</button>`).join("");
  document.body.appendChild(menu);
  const mw=menu.offsetWidth,mh=menu.offsetHeight;
  menu.style.left=Math.min(x,innerWidth-mw-10)+"px";
  menu.style.top=Math.min(y,innerHeight-mh-10)+"px";
  $$("[data-menu]",menu).forEach(b=>b.addEventListener("click",()=>{
    closeContextMenu();
    menuAction(b.dataset.menu,e);
  }));
  setTimeout(()=>document.addEventListener("mousedown",closeContextMenuOnce),0);
}
function closeContextMenuOnce(e){
  const m=$("#context-menu");
  if(m&&!m.contains(e.target)) closeContextMenu();
}
function closeContextMenu(){
  const m=$("#context-menu"); if(m) m.remove();
  document.removeEventListener("mousedown",closeContextMenuOnce);
}
async function menuAction(action,e){
  const paths=[...state.selected];
  switch(action){
    case "open": case "preview": case "edit": case "extract": case "rename":
      entryAction(action,e); break;
    case "download": downloadPaths([e]); break;
    case "download-selected": downloadSelected(); break;
    case "compress-selected": compressSelected(); break;
    case "cut": setClipboard("cut",paths); break;
    case "copy": setClipboard("copy",paths); break;
    case "paste": pasteClipboard(); break;
    case "duplicate":
      try{
        const data=await api("/api/copy",{method:"POST",body:{paths:[e.path],dest_path:parentOf(e.path)}});
        toast(`已创建副本 ${baseOf(data.copied[0])}`); refresh();
      }catch(ex){ toast(ex.message,"err"); }
      break;
    case "info": showInfo(e); break;
    case "delete": deletePaths(paths); break;
  }
}
function setClipboard(mode,paths){
  state.clipboard={mode,paths};
  toast(`已${mode==="cut"?"剪切":"复制"} ${paths.length} 项，进入目标目录后粘贴`,"info");
  renderSelection();
}
async function pasteClipboard(){
  if(!state.clipboard) return;
  const {mode,paths}=state.clipboard;
  try{
    const data=await api(mode==="cut"?"/api/move":"/api/copy",
      {method:"POST",body:{paths,dest_path:state.path}});
    const done=(data.moved||data.copied||[]).length;
    if(data.failures&&data.failures.length)
      toast(`${done} 项成功，${data.failures.length} 项失败：${data.failures[0].error}`,"err");
    else toast(`已${mode==="cut"?"移动":"复制"} ${done} 项到当前目录`);
    if(mode==="cut") state.clipboard=null;
    refresh();
  }catch(ex){ toast(ex.message,"err"); }
}
function refresh(){
  if(state.search) return runSearch(state.search.query);
  return load(state.path,false);
}

async function renameEntry(e){
  const name=await promptName({title:"重命名",label:"新名称",initial:e.name,submitText:"重命名",selectBase:!e.is_dir});
  if(!name||name===e.name) return;
  try{
    await api("/api/rename",{method:"POST",body:{path:e.path,new_name:name}});
    toast(`已重命名为 ${name}`); refresh();
  }catch(ex){ toast(ex.message,"err"); }
}
async function createEntry(type){
  const name=await promptName({
    title:type==="dir"?"新建文件夹":"新建文件",
    label:type==="dir"?"文件夹名称":"文件名称",
    placeholder:type==="dir"?"例如：照片":"例如：notes.txt",
    submitText:"创建"});
  if(!name) return;
  try{
    const data=await api("/api/create",{method:"POST",body:{path:state.path,name,type}});
    toast(`已创建 ${name}`);
    await load(state.path,false);
    if(type==="file"){
      const e=entryByPath(data.path);
      if(e&&e.kind==="text") editEntry(e);
    }
  }catch(ex){ toast(ex.message,"err"); }
}
async function deletePaths(paths){
  if(!paths.length) return;
  const entries=paths.map(p=>entryByPath(p)).filter(Boolean);
  const hasDir=entries.some(e=>e.is_dir);
  const ok=await confirmModal({
    title:"确认删除",
    body:`<p class="modal-note">将永久删除以下 ${paths.length} 项${hasDir?"（含文件夹内全部内容）":""}，<b>此操作不可恢复</b>：</p>
      <div class="danger-list">${paths.map(p=>`<span>${esc(p)}</span>`).join("")}</div>`,
    confirmText:`永久删除 ${paths.length} 项`,danger:true});
  if(!ok) return;
  try{
    const data=await api("/api/delete",{method:"POST",body:{paths,confirm:true}});
    if(data.failures&&data.failures.length)
      toast(`删除 ${data.deleted.length} 项，${data.failures.length} 项失败：${data.failures[0].error}`,"err");
    else toast(`已删除 ${data.deleted.length} 项`);
    state.selected.clear(); refresh();
  }catch(ex){ toast(ex.message,"err"); }
}
function downloadPaths(entries){
  if(entries.length===1&&!entries[0].is_dir){
    const a=document.createElement("a");
    a.href=downloadURL(entries[0].path); a.download=entries[0].name;
    document.body.appendChild(a); a.click(); a.remove();
    return;
  }
  // Form post: the browser streams the zip straight to disk.
  const form=document.createElement("form");
  form.method="POST"; form.action=BASE+"/api/download-zip"; form.style.display="none";
  const csrf=document.createElement("input");
  csrf.name="csrf_token"; csrf.value=CFG.csrfToken; form.appendChild(csrf);
  for(const e of entries){
    const input=document.createElement("input");
    input.name="paths"; input.value=e.path; form.appendChild(input);
  }
  document.body.appendChild(form); form.submit(); form.remove();
  toast("正在打包下载…","info");
}
function downloadSelected(){
  const entries=[...state.selected].map(p=>entryByPath(p)||{path:p,is_dir:false,name:baseOf(p)});
  if(entries.length) downloadPaths(entries);
}
async function compressSelected(){
  const paths=[...state.selected];
  if(!paths.length) return;
  const def=paths.length===1?baseOf(paths[0]).replace(/\.[^.]+$/,"")+".zip"
    :`archive-${new Date().toISOString().slice(0,10)}.zip`;
  const name=await promptName({title:"压缩为 zip",label:"压缩包名称（保存在当前目录）",initial:def,submitText:"开始压缩"});
  if(!name) return;
  try{
    toast("正在压缩…","info");
    const data=await api("/api/compress",{method:"POST",body:{paths,dest_path:state.path,name}});
    toast(`已生成 ${baseOf(data.path)}（${data.size_human}）`);
    refresh();
  }catch(ex){ toast(ex.message,"err"); }
}
async function showInfo(e){
  try{
    const info=await api(`/api/info?path=${encodeURIComponent(e.path)}`);
    const rows=[
      ["名称",info.name],["路径","/"+(info.path==="."?"":info.path)],
      ["类型",info.is_dir?"文件夹":typeLabel(e)+(info.is_symlink?"（符号链接）":"")],
      ["大小",formatBytes(info.size)+(info.capped?"（统计已截断）":"")],
    ];
    if(info.is_dir) rows.push(["包含",`${info.file_count} 个文件，${info.dir_count} 个文件夹`]);
    rows.push(["修改时间",formatTime(info.modified)],["权限",info.mode]);
    openModal({title:"属性",
      body:`<dl class="props">${rows.map(([k,v])=>`<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join("")}</dl>`,
      foot:`<button class="btn primary" data-close-btn>关闭</button>`})
      .el.querySelector("[data-close-btn]").addEventListener("click",function(){ this.closest(".modal-backdrop").remove(); });
  }catch(ex){ toast(ex.message,"err"); }
}

/* ---------------- preview / editor / extract ---------------- */
async function previewEntry(e){
  if(e.kind==="text"){
    try{
      const data=await api(`/api/text?path=${encodeURIComponent(e.path)}`);
      const m=openModal({title:esc(e.name),wide:true,
        body:`<pre style="margin:0;max-height:62dvh;overflow:auto;white-space:pre-wrap;word-break:break-word;font:13px/1.65 ui-monospace,Menlo,Consolas,monospace">${esc(data.content)||"<span class='modal-note'>（空文件）</span>"}</pre>`,
        foot:`<button class="btn" data-dl>${icon("download")} 下载</button>
              <button class="btn primary" data-edit>${icon("edit")} 编辑</button>`});
      $("[data-dl]",m.el).addEventListener("click",()=>downloadPaths([e]));
      $("[data-edit]",m.el).addEventListener("click",()=>{ m.close(); editEntry(e); });
    }catch(ex){ toast(ex.message,"err"); }
    return;
  }
  let inner="";
  if(e.kind==="image") inner=`<img src="${previewURL(e.path)}" alt="${esc(e.name)}">`;
  else if(e.kind==="video") inner=`<video controls autoplay preload="metadata" src="${previewURL(e.path)}"></video>`;
  else if(e.kind==="audio") inner=`<audio controls autoplay preload="metadata" src="${previewURL(e.path)}"></audio>`;
  else if(e.kind==="pdf") inner=`<iframe src="${previewURL(e.path)}" title="${esc(e.name)}"></iframe>`;
  else inner=`<div style="color:#cbd5e1;text-align:center;padding:56px 24px">
      <div class="file-icon kind-other" style="width:64px;height:64px;border-radius:18px;margin:0 auto 14px">${icon("file")}</div>
      <p>该类型不支持在线预览（${esc(typeLabel(e))}，${formatBytes(e.size)}）</p></div>`;
  const m=openModal({title:esc(e.name),wide:true,
    body:`<div class="preview-body" style="margin:-16px -20px">${inner}</div>`,
    foot:`<span class="modal-note" style="margin-right:auto">${esc(typeLabel(e))} · ${formatBytes(e.size)} · ${formatTime(e.modified)}</span>
          <button class="btn" data-open-new>新窗口打开</button>
          <button class="btn primary" data-dl>${icon("download")} 下载</button>`});
  $("[data-dl]",m.el).addEventListener("click",()=>downloadPaths([e]));
  $("[data-open-new]",m.el).addEventListener("click",()=>window.open(previewURL(e.path),"_blank"));
}

async function editEntry(e){
  let data;
  try{ data=await api(`/api/text?path=${encodeURIComponent(e.path)}`); }
  catch(ex){ toast(ex.message,"err"); return; }
  let modified=data.modified, dirty=false, tryCloseFn=null;
  const m=openModal({title:`${icon("edit")} ${esc(e.name)}`,full:true,
    onCloseRequest:()=>{ if(tryCloseFn) tryCloseFn(); },
    body:`<div class="editor-wrap">
        <div class="editor-gutter" id="editor-gutter">1</div>
        <textarea class="editor-area" id="editor-area" spellcheck="false" aria-label="编辑 ${esc(e.name)}"></textarea>
      </div>`,
    foot:`<span class="editor-status" id="editor-status" style="margin-right:auto"></span>
          <button class="btn" data-wrap>自动换行</button>
          <button class="btn" data-cancel>关闭</button>
          <button class="btn primary" data-save>${icon("save")} 保存 (Ctrl+S)</button>`});
  const area=$("#editor-area",m.el), gutter=$("#editor-gutter",m.el), status=$("#editor-status",m.el);
  area.value=data.content;
  const updateGutter=()=>{
    const lines=area.value.split("\n").length;
    gutter.textContent=Array.from({length:lines},(_,i)=>i+1).join("\n");
    gutter.scrollTop=area.scrollTop;
    status.textContent=`${lines} 行 · ${formatBytes(new Blob([area.value]).size)}${dirty?" · 未保存":" · 已保存"}`;
    status.classList.toggle("dirty",dirty);
  };
  area.addEventListener("input",()=>{ dirty=true; updateGutter(); });
  area.addEventListener("scroll",()=>{ gutter.scrollTop=area.scrollTop; });
  area.addEventListener("keydown",ev=>{
    if(ev.key==="Tab"){
      ev.preventDefault();
      const {selectionStart:s,selectionEnd:end}=area;
      area.setRangeText("    ",s,end,"end");
      dirty=true; updateGutter();
    }
    if((ev.ctrlKey||ev.metaKey)&&ev.key.toLowerCase()==="s"){ ev.preventDefault(); save(); }
  });
  async function save(){
    const btn=$("[data-save]",m.el); btn.disabled=true;
    try{
      const res=await api("/api/text",{method:"PUT",body:{
        path:e.path,content:area.value,expected_modified:modified}});
      modified=res.modified; dirty=false; updateGutter();
      toast(`已保存 ${e.name}`); refresh();
    }catch(ex){ toast(ex.message,"err"); }
    btn.disabled=false;
  }
  $("[data-save]",m.el).addEventListener("click",save);
  $("[data-wrap]",m.el).addEventListener("click",()=>area.classList.toggle("wrap"));
  const tryClose=tryCloseFn=async()=>{
    if(dirty && !(await confirmModal({title:"放弃未保存的修改？",
      body:`<p class="modal-note">「${esc(e.name)}」有未保存的修改，关闭后将丢失。</p>`,
      confirmText:"放弃修改",danger:true}))) return;
    m.close();
  };
  $("[data-cancel]",m.el).addEventListener("click",tryClose);
  updateGutter(); area.focus();
}

async function extractEntry(e){
  let list;
  try{ list=await api(`/api/archive/list?path=${encodeURIComponent(e.path)}`); }
  catch(ex){ toast(ex.message,"err"); return; }
  const rows=list.entries.slice(0,300).map(en=>
    `<tr><td>${en.is_dir?"[目录] ":""}${esc(en.name)}</td><td style="white-space:nowrap;color:var(--muted)">${en.is_dir?"—":formatBytes(en.size)}</td></tr>`).join("");
  const m=openModal({title:`解压 ${esc(e.name)}`,wide:true,
    body:`
      <p class="modal-note" style="margin-top:0">格式 ${esc(list.format)} · 共 ${list.entries.length}${list.truncated?"+":""} 个条目${list.entries.length>300?"（下表只显示前 300 个）":""}。解压到当前目录「${esc(state.path==="."?CFG.rootName:state.path)}」。</p>
      <div class="archive-list"><table><thead><tr><th>条目</th><th>大小</th></tr></thead><tbody>${rows||'<tr><td colspan="2">（空压缩包）</td></tr>'}</tbody></table></div>
      <div style="height:14px"></div>
      <label class="check-row"><input type="checkbox" class="check" id="extract-subdir" checked>
        <span>解压到同名子文件夹（推荐，避免文件散落）</span></label>
      <div class="field" style="margin-top:8px"><label>遇到同名文件时</label>
        <div class="radio-row">
          <label class="radio-card"><input type="radio" name="extract-overwrite" value="skip" checked>
            <span><b>跳过</b><span>保留服务器上已有的文件</span></span></label>
          <label class="radio-card"><input type="radio" name="extract-overwrite" value="overwrite">
            <span><b>覆盖</b><span>用压缩包内的文件替换已有文件</span></span></label>
          <label class="radio-card"><input type="radio" name="extract-overwrite" value="fail">
            <span><b>报错停止</b><span>只要有同名文件就中止（已解压的部分保留）</span></span></label>
        </div></div>`,
    foot:`<button class="btn" data-cancel>取消</button>
          <button class="btn primary" data-ok>${icon("extract")} 开始解压</button>`});
  $("[data-cancel]",m.el).addEventListener("click",()=>m.close());
  $("[data-ok]",m.el).addEventListener("click",async()=>{
    const btn=$("[data-ok]",m.el); btn.disabled=true; btn.textContent="正在解压…";
    try{
      const data=await api("/api/archive/extract",{method:"POST",body:{
        path:e.path,dest_path:state.path,
        create_subdir:$("#extract-subdir",m.el).checked,
        overwrite:$("input[name=extract-overwrite]:checked",m.el).value}});
      const s=data.stats;
      m.close();
      toast(`解压完成：${s.files} 个文件、${s.dirs} 个文件夹（${formatBytes(s.bytes)}）${(s.skipped_total||s.skipped.length)?`，跳过 ${s.skipped_total||s.skipped.length} 项`:""}`);
      if(s.dest&&s.dest!==state.path) navigate(s.dest); else refresh();
    }catch(ex){ toast(ex.message,"err"); btn.disabled=false; btn.innerHTML=`${icon("extract")} 开始解压`; }
  });
}

/* ---------------- upload ---------------- */
function dirsOf(items){
  const dirs=new Set();
  for(const {relPath} of items){
    const parts=relPath.split("/");
    for(let i=1;i<parts.length;i++) dirs.add(parts.slice(0,i).join("/"));
  }
  return [...dirs];
}
let uploadXHR=null;
function startUpload(items,dirs,overwrite=false){
  if(!items.length&&!dirs.length) return;
  const form=new FormData();
  form.append("directories",JSON.stringify(dirs));
  let totalBytes=0;
  for(const {file,relPath} of items){
    form.append("relative_path",relPath);
    form.append("file",file,file.name);
    totalBytes+=file.size;
  }
  const panel=$("#upload-panel"),bar=$("#upload-bar"),
        detail=$("#upload-detail"),pct=$("#upload-pct"),title=$("#upload-title");
  panel.classList.add("show");
  title.textContent=`正在上传 ${items.length} 个文件到「${state.path==="."?CFG.rootName:state.path}」`;
  detail.textContent=items.length===1?items[0].relPath:`共 ${formatBytes(totalBytes)}`;
  bar.style.width="0%"; pct.textContent="0%";
  const xhr=new XMLHttpRequest();
  uploadXHR=xhr;
  xhr.open("POST",`${BASE}/api/upload?path=${encodeURIComponent(state.path)}&overwrite=${overwrite?1:0}`);
  xhr.setRequestHeader("X-CSRF-Token",CFG.csrfToken);
  xhr.upload.addEventListener("progress",ev=>{
    if(!ev.lengthComputable) return;
    const p=Math.round(ev.loaded/ev.total*100);
    bar.style.width=p+"%";
    pct.textContent=`${p}% · ${formatBytes(ev.loaded)} / ${formatBytes(ev.total)}`;
  });
  xhr.addEventListener("load",()=>{
    panel.classList.remove("show"); uploadXHR=null;
    let data=null; try{ data=JSON.parse(xhr.responseText); }catch{}
    if(xhr.status<200||xhr.status>=300){
      toast((data&&data.error)||`上传失败（HTTP ${xhr.status}）`,"err"); return;
    }
    const results=data.results||[];
    const skipped=results.filter(r=>r.status==="skipped");
    const errors=results.filter(r=>r.status==="error");
    if(data.uploaded) toast(`已上传 ${data.uploaded} 个文件`);
    if(errors.length) toast(`${errors.length} 个文件上传失败：${errors[0].path}（${errors[0].error}）`,"err");
    refresh();
    if(skipped.length&&!overwrite){
      confirmModal({title:"有同名文件未覆盖",
        body:`<p class="modal-note">以下 ${skipped.length} 个文件在服务器上已存在，刚才没有覆盖。是否重新上传并覆盖它们？</p>
          <div class="danger-list" style="background:var(--warn-soft)">${skipped.slice(0,50).map(r=>`<span>${esc(r.path)}</span>`).join("")}</div>`,
        confirmText:"覆盖重新上传",danger:true})
        .then(ok=>{ if(ok) startUpload(items,dirs,true); });
    }
  });
  xhr.addEventListener("error",()=>{ panel.classList.remove("show"); toast("上传失败：网络错误","err"); });
  xhr.addEventListener("abort",()=>{ panel.classList.remove("show"); toast("已取消上传","info"); });
  $("#upload-cancel").onclick=()=>xhr.abort();
  xhr.send(form);
}
function setupDragDrop(){
  let depth=0;
  const overlay=$("#drop-overlay");
  addEventListener("dragenter",e=>{
    if(!e.dataTransfer||![...e.dataTransfer.types].includes("Files")) return;
    e.preventDefault(); depth++; overlay.hidden=false;
  });
  addEventListener("dragleave",e=>{ e.preventDefault(); if(--depth<=0){ depth=0; overlay.hidden=true; } });
  addEventListener("dragover",e=>e.preventDefault());
  addEventListener("drop",async e=>{
    e.preventDefault(); depth=0; overlay.hidden=true;
    if(!e.dataTransfer) return;
    const items=[],dirs=[];
    const entries=[...e.dataTransfer.items]
      .map(it=>it.webkitGetAsEntry&&it.webkitGetAsEntry()).filter(Boolean);
    if(entries.length){
      for(const entry of entries) await walkEntry(entry,"",items,dirs);
    }else{
      for(const f of e.dataTransfer.files) items.push({file:f,relPath:f.name});
    }
    if(items.length||dirs.length) startUpload(items,[...new Set([...dirs,...dirsOf(items)])]);
  });
}
function walkEntry(entry,prefix,items,dirs){
  return new Promise(resolve=>{
    const relPath=prefix?prefix+"/"+entry.name:entry.name;
    if(entry.isFile){
      entry.file(f=>{ items.push({file:f,relPath}); resolve(); },()=>resolve());
    }else if(entry.isDirectory){
      dirs.push(relPath);
      const reader=entry.createReader();
      const readBatch=()=>{
        reader.readEntries(async batch=>{
          if(!batch.length){ resolve(); return; }
          for(const child of batch) await walkEntry(child,relPath,items,dirs);
          readBatch(); // readEntries returns at most 100 at a time
        },()=>resolve());
      };
      readBatch();
    }else resolve();
  });
}

/* ---------------- global actions & keys ---------------- */
async function onActionClick(e){
  const btn=e.target.closest("[data-action]");
  if(!btn) return;
  switch(btn.dataset.action){
    case "theme": toggleTheme(); break;
    case "logout":
      try{ await api("/api/logout",{method:"POST",body:{}}); }catch{}
      location.reload(); break;
    case "upload-files": $("#file-input").click(); break;
    case "upload-folder": $("#folder-input").click(); break;
    case "new-file": createEntry("file"); break;
    case "new-folder": createEntry("dir"); break;
    case "paste": pasteClipboard(); break;
    case "cancel-clipboard": state.clipboard=null; renderSelection(); break;
    case "download-selected": downloadSelected(); break;
    case "compress-selected": compressSelected(); break;
    case "delete-selected": deletePaths([...state.selected]); break;
    case "cut-selected": setClipboard("cut",[...state.selected]); break;
    case "copy-selected": setClipboard("copy",[...state.selected]); break;
    case "clear-selection": state.selected.clear(); renderList(); renderSelection(); break;
    case "clear-search": { const si=$("#search-input"); if(si) si.value=""; state.filter=""; clearSearch(); break; }
    case "view-list": state.view="list"; localStorage.setItem("wfm-view","list"); renderList(); break;
    case "view-grid": state.view="grid"; localStorage.setItem("wfm-view","grid"); renderList(); break;
    case "refresh": refresh(); break;
  }
}
function onKeydown(e){
  const inField=/^(INPUT|TEXTAREA|SELECT)$/.test(document.activeElement?.tagName||"")
    || document.activeElement?.isContentEditable;
  if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==="k"){
    e.preventDefault(); $("#search-input")?.focus(); $("#search-input")?.select(); return;
  }
  if(inField||$(".modal-backdrop")) return;
  const paths=[...state.selected];
  if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==="a"){
    e.preventDefault();
    visibleEntries().forEach(en=>state.selected.add(en.path));
    renderList(); renderSelection();
  }else if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==="x"&&paths.length){
    e.preventDefault(); setClipboard("cut",paths);
  }else if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==="c"&&paths.length){
    setClipboard("copy",paths);
  }else if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==="v"&&state.clipboard){
    e.preventDefault(); pasteClipboard();
  }else if((e.key==="Delete"||e.key==="Backspace")&&paths.length){
    e.preventDefault(); deletePaths(paths);
  }else if(e.key==="F2"&&paths.length===1){
    e.preventDefault(); renameEntry(entryByPath(paths[0]));
  }else if(e.key==="Enter"&&paths.length===1){
    openEntry(entryByPath(paths[0]));
  }else if(e.key==="Escape"){
    closeContextMenu();
    if(state.selected.size){ state.selected.clear(); renderList(); renderSelection(); }
  }
}

/* ---------------- boot ---------------- */
if(CFG.authenticated) renderApp(); else renderLogin();
