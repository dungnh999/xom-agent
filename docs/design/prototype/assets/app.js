(() => {
  'use strict';
  const D=window.XOM_DATA, KEY='xom-agent-prototype-v1';
  const $=(s,r=document)=>r.querySelector(s), $$=(s,r=document)=>[...r.querySelectorAll(s)];
  const esc=s=>String(s??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
  const icons=n=>D.icons[n]||'';
  const defaults=()=>({theme:'dark',projects:[],tasks:JSON.parse(JSON.stringify(D.tasks)),approvals:{},accounts:{},messages:[],forms:{},selectedProject:'Link in Bio SaaS',selectedAgent:'Developer',selectedTask:'DEV-004',selectedApproval:'design',read:false,collapsed:false});
  let state=defaults(), toastTimer, current='', activeFilter='all', dragged=null, fileName='package.json';
  try {const raw=JSON.parse(localStorage.getItem(KEY)||'null');if(raw&&typeof raw==='object')state={...state,...raw};}catch{}
  function save(){try{localStorage.setItem(KEY,JSON.stringify(state));return true}catch{return false}}
  function toast(msg){const t=$('#toast');t.textContent=msg;t.classList.add('show');clearTimeout(toastTimer);toastTimer=setTimeout(()=>t.classList.remove('show'),2800)}
  function applyTheme(){let theme=state.theme;if(theme==='system')theme=matchMedia('(prefers-color-scheme:light)').matches?'light':'dark';document.documentElement.dataset.theme=theme}
  applyTheme();
  if(matchMedia('(prefers-color-scheme:light)').addEventListener)matchMedia('(prefers-color-scheme:light)').addEventListener('change',()=>{if(state.theme==='system')applyTheme()});
  const standalone=document.body.dataset.mode==='standalone';
  function allProjects(){return [...D.projects,...state.projects]}
  function pageScope(){return $('#page-'+current)||document}
  function badge(s,c=''){return '<span class="badge '+esc(c)+'"><i class="dot"></i>'+esc(s)+'</span>'}
  function go(p){if(!D.titles[p])return;if(standalone){if(location.hash!=='#'+p)location.hash=p;else activate(p)}else location.href=p+'.html'}
  function bindLinks(){if(standalone)$$('[data-route]').forEach(a=>a.setAttribute('href','#'+a.dataset.route))}
  function selectPage(){let p=standalone?location.hash.slice(1):document.body.dataset.initialPage;if(!D.titles[p])p='dashboard';activate(p)}
  function activate(p){
    current=p;activeFilter='all';
    $$('.page').forEach(el=>el.classList.toggle('active',el.dataset.page===p));
    const root=pageScope();
    $$('[data-filter]',root).forEach(b=>b.classList.toggle('active',b.dataset.filter==='all'));$$('[data-filter-item]',root).forEach(x=>x.classList.remove('hide'));
    $$('.nav-link').forEach(el=>{
      const canonical={pipeline:'project-detail','agent-detail':'agents','task-detail':'tasks',source:'files','approval-detail':'approvals',backup:'settings',setup:'settings'}[p]||p;
      el.classList.toggle('active',el.dataset.route===canonical);
      if(el.dataset.route===canonical)el.setAttribute('aria-current','page');else el.removeAttribute('aria-current');
    });
    $('#current-title').textContent=D.titles[p];document.title='xóm Agent · '+D.titles[p];
    $('#shell').classList.remove('menu-open');$('#shell').classList.toggle('compact-shell',!!state.collapsed);
    window.scrollTo(0,0);
    $$('[data-project-title]',root).forEach(el=>el.textContent=state.selectedProject);
    if(p==='project-detail'||p==='pipeline'){
      const pr=allProjects().find(x=>x.name===state.selectedProject);
      const existing=$('.project-notice',root);if(existing)existing.remove();
      if(pr&&pr.name!=='Link in Bio SaaS'){
        const note=document.createElement('div');note.className='note project-notice';note.style.marginBottom='16px';
        note.textContent='Dự án: '+pr.name+' · Tiến độ đã lưu: '+(pr.progress??0)+'%. Pipeline, task và thông tin kỹ thuật bên dưới là dữ liệu mẫu của Link in Bio SaaS, chưa phải dữ liệu dự án này.';
        $('.page-head',root).after(note);
      }
    }
    renderProjects();
    if(p==='tasks')renderTasks();
    if(p==='chat')renderMessages();
    if(p==='agent-detail')renderAgent();
    if(p==='task-detail')renderTaskDetail();
    if(p==='accounts')renderAccounts();
    if(p==='approval-detail'||p==='approvals')renderApprovals();
    if(p==='notifications'&&state.read)markRead(false);
    restoreForms();
    renderCounters();bindLinks();
  }
  function renderCounters(){
    $$('[data-project-count]').forEach(e=>e.textContent=String(allProjects().length).padStart(2,'0'));
    $$('[data-approval-count]').forEach(e=>e.textContent=String(Object.keys(D.approvals).filter(k=>!state.approvals[k]).length).padStart(2,'0'));
  }
  function renderProjects(){
    const list=$('[data-project-list]',pageScope());if(!list)return;
    $$('[data-created-project]',list).forEach(e=>e.remove());
    for(const p of state.projects){
      const a=document.createElement('a');a.className='card project-card';a.href=standalone?'#project-detail':'project-detail.html';a.dataset.route='project-detail';a.dataset.project=p.name;a.dataset.filterItem=p.status;a.dataset.createdProject='true';
      a.innerHTML='<div class="row between"><span class="project-symbol">'+icons('Link')+'</span>'+badge(p.status,'purple')+'</div><div><h2>'+esc(p.name)+'</h2><p class="desc">'+esc(p.description)+'</p></div><div><div class="row between"><small>Tiến độ</small><b>0%</b></div><div class="bar purple-bar"><i style="width:0%"></i></div></div><small>Vừa tạo · Demo</small>';
      list.append(a);
    }
    const all=$('[data-filter-group=projects] [data-filter=all]',pageScope());if(all)all.textContent='Tất cả ('+allProjects().length+')';
    const planning=$('[data-filter-group=projects] [data-filter=Planning]',pageScope());if(planning)planning.textContent='Lên kế hoạch ('+allProjects().filter(x=>x.status==='Planning').length+')';
  }
  function agentAvatar(name){const a=D.agents.find(x=>x.name===name)||D.agents[0];return '<span class="avatar" style="background:'+a.color+'">'+esc(a.short)+'</span>'}
  function renderTasks(){
    const root=pageScope();
    for(const s of ['todo','progress','done']){
      const column=$('[data-column="'+s+'"]',root);if(!column)continue;
      const ts=state.tasks.filter(t=>t.status===s);
      $('[data-column-count]',column).textContent=ts.length;
      $('[data-task-list]',column).innerHTML=ts.map(t=>'<article class="task" draggable="true" data-task="'+esc(t.id)+'" data-status="'+s+'"><div class="row between"><small class="mono">'+esc(t.id)+'</small>'+badge(t.priority,t.priority==='High'?'red':'amber')+'</div><a href="task-detail.html" data-route="task-detail" data-task-select="'+esc(t.id)+'"><h3>'+esc(t.title)+'</h3></a><div class="row between"><span class="row" style="gap:5px">'+agentAvatar(t.agent)+'<small>'+esc(t.agent)+'</small></span><select class="task-move" aria-label="Trạng thái task '+esc(t.id)+'">'+[['todo','To do'],['progress','In progress'],['done','Done']].map(([v,n])=>'<option value="'+v+'" '+(v===s?'selected':'')+'>'+n+'</option>').join('')+'</select></div></article>').join('')||'<div class="empty">Chưa có task</div>';
    }
    const tbody=$('#task-table tbody',root);
    if(tbody)tbody.innerHTML=state.tasks.map(t=>'<tr><td><a class="mono" href="task-detail.html" data-route="task-detail" data-task-select="'+esc(t.id)+'">'+esc(t.id)+'</a></td><td>'+esc(t.title)+'</td><td>'+esc(t.agent)+'</td><td>'+badge({todo:'To do',progress:'In progress',done:'Done'}[t.status],t.status==='done'?'green':'purple')+'</td><td>'+esc(t.priority)+'</td></tr>').join('');
    bindLinks();
  }
  function moveTask(id,s){const t=state.tasks.find(x=>x.id===id);if(t&&['todo','progress','done'].includes(s)){t.status=s;save();renderTasks();toast('Đã chuyển '+id+' · demo')}}
  function renderAgent(){
    const root=pageScope(),a=D.agents.find(x=>x.name===state.selectedAgent)||D.agents[3];
    $('[data-agent-title]',root).textContent=a.name;
    const f=$('[data-form=agent]',root);f.elements['agent-name'].value=a.name;f.elements.role.value=a.role;f.elements.account.value=a.account;
    const ins=$('[data-form=instruction] textarea',root);
    ins.value='# Vai trò: '+a.name+'\n\nBạn là '+a.role+'.\n- '+a.desc+'\n- Chỉ thao tác trong workspace được cấp quyền.\n- Ghi lại kết quả và artifact.\n- Không tự deploy production.';
  }
  function renderTaskDetail(){
    const t=state.tasks.find(x=>x.id===state.selectedTask)||state.tasks[0],root=pageScope();if(!t)return;
    $('[data-task-title]',root).textContent=t.id+' · '+t.title;
    const f=$('[data-form=task-detail]',root);f.elements.agent.value=t.agent;f.elements.status.value={todo:'To do',progress:'In progress',done:'Done'}[t.status];f.elements.priority.value=t.priority;
  }
  function renderMessages(){
    const box=$('#messages',pageScope());if(!box)return;
    $$('[data-added-message]',box).forEach(e=>e.remove());
    for(const m of state.messages.filter(m=>m.project===state.selectedProject)){
      const e=document.createElement('div');e.className='message owner';e.dataset.addedMessage='true';e.dataset.messageAgent='Owner';
      e.innerHTML='<span class="avatar">DH</span><div style="min-width:0"><div class="row"><b>Owner</b><small>'+esc(m.time)+'</small></div><div class="bubble">'+esc(m.text)+'</div></div>';
      box.append(e);
    }
    if(state.selectedProject!=='Link in Bio SaaS')$$('[data-message-agent]:not([data-added-message])',box).forEach(e=>e.classList.add('hide'));
    else $$('[data-message-agent]:not([data-added-message])',box).forEach(e=>e.classList.remove('hide'));
    box.scrollTop=box.scrollHeight;
  }
  function renderAccounts(){
    $$('[data-account]',pageScope()).forEach(e=>{
      const c=!!state.accounts[e.dataset.account];$('[data-account-status]',e).innerHTML=badge(c?'Đã kết nối (demo)':'Chưa kết nối',c?'green':'amber');
    });
  }
  function renderApprovals(){
    $$('[data-approval]',pageScope()).forEach(e=>{
      const s=state.approvals[e.dataset.approval]||'pending';e.dataset.filterItem=s;
      $('[data-decision]',e).innerHTML=badge({pending:'Pending',approved:'Approved',rejected:'Changes requested'}[s],{pending:'amber',approved:'green',rejected:'red'}[s]);
      $$('[data-action=approve],[data-action=reject]',e).forEach(b=>b.disabled=s!=='pending');
    });
    const selected=$('[data-selected-decision]',pageScope());if(selected){const s=state.approvals[state.selectedApproval]||'pending';selected.innerHTML=badge({pending:'Pending',approved:'Approved',rejected:'Changes requested'}[s],s==='approved'?'green':s==='pending'?'amber':'red');$('[data-approval-title]',pageScope()).textContent=D.approvals[state.selectedApproval]||'Yêu cầu phê duyệt';const desc=$('[data-approval-description]',pageScope());if(desc)desc.textContent=state.selectedApproval==='release'?'Bản build MVP mẫu; cần kiểm tra QA và được Owner duyệt trước khi phát hành.':'Thiết kế dashboard, design system, responsive layout và các trạng thái chính đã được chuẩn bị.'}
    const pending=$('[data-filter-group=approvals] [data-filter=pending]',pageScope());if(pending)pending.textContent='Chờ duyệt ('+Object.keys(D.approvals).filter(k=>!state.approvals[k]).length+')';
    renderCounters();
  }
  function decision(id,s){if(!D.approvals[id])return;state.approvals[id]=s;save();renderApprovals();if(activeFilter!=='all')applyFilter(activeFilter);toast(s==='approved'?'Đã phê duyệt bản mẫu. Không deploy.':'Đã lưu yêu cầu chỉnh sửa.')}
  function applyFilter(v){activeFilter=v;const root=pageScope();$$('[data-filter]',root).forEach(b=>b.classList.toggle('active',b.dataset.filter===v));$$('[data-filter-item]',root).forEach(x=>x.classList.toggle('hide',v!=='all'&&x.dataset.filterItem!==v))}
  function openModal(title,html){$('#modal-title').textContent=title;$('#modal-content').innerHTML=html;$('#modal').classList.add('show');bindLinks();const input=$('input,textarea', $('#modal-content'));if(input)input.focus()}
  function closeModal(){$('#modal').classList.remove('show');$('#modal-content').innerHTML=''}
  function download(name,content,type='text/plain'){const a=document.createElement('a');a.href=URL.createObjectURL(new Blob([content],{type}));a.download=name;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),1500)}
  async function copy(text){try{await navigator.clipboard.writeText(text);toast('Đã copy')}catch{const t=document.createElement('textarea');t.value=text;document.body.append(t);t.select();const ok=document.execCommand('copy');t.remove();toast(ok?'Đã copy':'Không thể copy tự động')}}
  function markRead(show=true){state.read=true;save();$$('[data-unread]').forEach(e=>{e.dataset.unread='false';const d=$('.dot',e);if(d)d.classList.add('hide')});$$('.notify-dot').forEach(e=>e.classList.add('hide'));if(show)toast('Đã đánh dấu tất cả là đã đọc')}
  function formKey(f){let k=f.dataset.form;if(['agent','instruction','limits'].includes(k))k+=':'+state.selectedAgent;return k}
  function restoreForms(){
    $$('form[data-form]',pageScope()).forEach(f=>{
      const v=state.forms[formKey(f)];if(!v)return;
      for(const [key,value] of Object.entries(v)){const e=f.elements.namedItem(key);if(!e)continue;if(e.type==='checkbox')e.checked=!!value;else if(e.type!=='password')e.value=value}
    });
    const f=$('[data-form=appearance]',pageScope());if(f)f.elements.theme.value=state.theme[0].toUpperCase()+state.theme.slice(1);
  }
  function taskModal(){
    openModal('Tạo task mới','<form class="form" data-form="new-task"><label class="field"><span>Tiêu đề *</span><input name="title" required maxlength="100" placeholder="Mô tả nhiệm vụ"></label><label class="field"><span>Agent</span><select name="agent">'+D.agents.map(a=>'<option>'+esc(a.name)+'</option>').join('')+'</select></label><label class="field"><span>Ưu tiên</span><select name="priority"><option>Medium</option><option>High</option><option>Low</option></select></label><button class="btn primary" type="submit">'+icons('Plus')+'Tạo nhiệm vụ</button></form>')
  }
  function searchModal(){
    openModal('Tìm kiếm','<input type="search" id="global-search" placeholder="Tên màn hình, dự án, nhiệm vụ..."><div id="search-results" class="list" style="margin-top:14px;max-height:55vh;overflow:auto"></div>');
    const render=()=>{const q=$('#global-search').value.toLowerCase().trim();const matches=[...Object.entries(D.titles).map(([p,t])=>({p,t,d:'Màn hình'})),...allProjects().map(p=>({p:'project-detail',t:p.name,d:'Dự án',project:p.name})),...state.tasks.map(t=>({p:'task-detail',t:t.id+' · '+t.title,d:'Nhiệm vụ',task:t.id}))].filter(x=>x.t.toLowerCase().includes(q)).slice(0,20);
      $('#search-results').innerHTML=matches.map(x=>'<a class="list-row" href="'+(standalone?'#'+x.p:x.p+'.html')+'" data-route="'+x.p+'"'+(x.project?' data-project="'+esc(x.project)+'"':'')+(x.task?' data-task-select="'+esc(x.task)+'"':'')+'>'+icons('Search')+'<div class="list-body"><strong>'+esc(x.t)+'</strong><small>'+x.d+'</small></div>'+icons('ChevronRight')+'</a>').join('')||'<div class="empty">Không tìm thấy kết quả</div>'};$('#global-search').addEventListener('input',render);render();
  }
  document.addEventListener('click',e=>{
    const a=e.target.closest('[data-route]');if(a){e.preventDefault();if(a.dataset.project)state.selectedProject=a.dataset.project;if(a.dataset.agent)state.selectedAgent=a.dataset.agent;if(a.dataset.taskSelect)state.selectedTask=a.dataset.taskSelect;if(a.dataset.approvalSelect)state.selectedApproval=a.dataset.approvalSelect;save();closeModal();go(a.dataset.route);return}
    const b=e.target.closest('button[data-action], [data-action]');if(!b)return;
    const action=b.dataset.action, root=pageScope(), id=b.dataset.id;
    if(b.disabled)return;
    if(b.dataset.file){fileName=b.dataset.file;$$('[data-file]',root).forEach(x=>x.classList.toggle('active',x===b));$('[data-file-title]',root).textContent=fileName;$('[data-file-code]',root).textContent=D.files[fileName]||'';return}
    if(action==='toggle-sidebar'){if(innerWidth<=600)$('#shell').classList.toggle('menu-open');else {state.collapsed=!state.collapsed;$('#shell').classList.toggle('compact-shell',state.collapsed);save()}return}
    if(action==='toggle-theme'){state.theme=document.documentElement.dataset.theme==='light'?'dark':'light';applyTheme();save();return}
    if(action==='search'){searchModal();return}
    if(action==='close-modal'){closeModal();return}
    if(action==='profile'){openModal('Owner profile','<div class="row"><span class="avatar large">DH</span><div><b>Dung Huy</b><p class="muted">Owner · Prototype</p></div></div><div class="divider" style="margin:16px 0"></div><div class="stack"><a class="btn" data-route="settings" href="settings.html">System Settings</a><a class="btn" data-route="setup" href="setup.html">Initial Setup</a><a class="btn" data-route="login" href="login.html">Login demo</a></div>');return}
    if(action==='new-task'){taskModal();return}
    if(action==='kanban-view'||action==='list-view'){if($('#kanban',root)){$('#kanban',root).classList.toggle('hide',action==='list-view');$('#task-table',root).classList.toggle('hide',action==='kanban-view')}return}
    if(action==='approve'||action==='reject'){decision(id,action==='approve'?'approved':'rejected');return}
    if(action==='approve-selected'||action==='reject-selected'){decision(state.selectedApproval,action==='approve-selected'?'approved':'rejected');return}
    if(action==='account-login'||action==='account-logout'){state.accounts[id]=action==='account-login';save();renderAccounts();toast(action==='account-login'?'Trạng thái đăng nhập demo; không có kết nối thật.':'Đã đăng xuất demo.');return}
    if(action.startsWith('device-')){const type=action.slice(7);$('[data-preview]',root).dataset.device=type;$$('[data-device-controls] [data-action^=device-]',root).forEach(x=>x.classList.toggle('primary',x===b));return}
    if(action==='toggle-log'||action==='toggle-run'){const paused=b.dataset.paused==='true';b.dataset.paused=String(!paused);b.innerHTML=paused?'Tạm dừng':'Tiếp tục';toast(paused?'Đã tiếp tục mô phỏng':'Đã tạm dừng mô phỏng');return}
    if(action==='clear-log'){const t=$('#terminal',root);if(t)t.textContent='Đã xóa log demo.';return}
    if(action==='export-log'){download('xom-agent-demo.log',$('#terminal',root).innerText);return}
    if(action==='copy-file'){copy($('[data-file-code]',root).textContent);return}
    if(action==='download-file'){download(fileName,$('[data-file-code]',root).textContent);return}
    if(action==='folder'){toast('Các thư mục mẫu đã được mở');return}
    if(action==='reset-instruction'){delete state.forms['instruction:'+state.selectedAgent];renderAgent();save();toast('Đã khôi phục instruction mặc định');return}
    if(action==='mark-read'){markRead();return}
    if(action==='backup'){download('xom-agent-demo-backup.json',JSON.stringify({format:'xom-agent-prototype-v1',state},null,2),'application/json');return}
    if(action==='restore'){const f=$('#restore-file',root).files[0];if(!f){toast('Chọn file backup trước');return}f.text().then(t=>{const o=JSON.parse(t);if(o.format!==KEY||!o.state||!Array.isArray(o.state.tasks)||!Array.isArray(o.state.projects)||!Array.isArray(o.state.messages))throw Error('invalid');state={...defaults(),...o.state};save();applyTheme();activate(current);toast('Đã khôi phục dữ liệu demo')}).catch(()=>toast('File backup không hợp lệ'));return}
    if(action==='export-activity'){download('xom-agent-demo-audit.csv','time,actor,action,object,result\n2026-12-29 14:04,Developer,task.progress,DEV-004,Success\n2026-12-29 11:15,QA,task.created,QA-001,Success\n2026-12-29 10:47,Designer,approval.requested,UI Design,Pending','text/csv');return}
    if(action==='attach'){openModal('Tệp đính kèm demo','<p class="muted">Giao diện mẫu không tải tệp lên server.</p><input style="margin-top:12px" type="file"><div style="margin-top:14px"><button class="btn" data-action="close-modal">Đóng</button></div>');return}
    if(action==='preview-cta'){toast('Đây là preview giao diện demo, không phải sản phẩm thật.');return}
    if(action==='refresh' || action==='refresh-preview'){toast('Đã làm mới giao diện mẫu');return}
  });
  document.addEventListener('click',e=>{
    const filter=e.target.closest('[data-filter]');if(filter){applyFilter(filter.dataset.filter);return}
    const file=e.target.closest('[data-file]');if(file?.dataset.file){fileName=file.dataset.file;const root=pageScope();$$('[data-file]',root).forEach(x=>x.classList.toggle('active',x===file));$('[data-file-title]',root).textContent=fileName;$('[data-file-code]',root).textContent=D.files[fileName]||''}
    const commit=e.target.closest('[data-commit]');if(commit){const key=commit.dataset.commit;const root=pageScope();$('[data-diff-title]',root).textContent=key+' · Sample commit';$('#git-diff',root).innerHTML='<div class="time">@@ demo diff @@</div><div class="err">- previous implementation</div><div class="ok">+ '+esc(commit.innerText.split('\n')[0])+'</div>';$$('[data-commit]',root).forEach(x=>x.classList.toggle('primary',x===commit))}
    if(e.target===$('#modal'))closeModal();
  });
  document.addEventListener('change',e=>{
    const el=e.target;
    if(el.matches('.task-move'))moveTask(el.closest('[data-task]').dataset.task,el.value);
    if(el.name==='chat-agent'){const root=pageScope();$$('[data-message-agent]',root).forEach(x=>x.classList.toggle('hide',(el.value!=='Tất cả'&&x.dataset.messageAgent!==el.value)||(!x.dataset.addedMessage&&state.selectedProject!=='Link in Bio SaaS')))}
    if(el.matches('[name=task-project],[name=log-project],[name=log-agent],[name=period]'))toast('Đã chọn bộ lọc demo · dữ liệu mẫu không thay đổi');
  });
  document.addEventListener('submit',e=>{
    const f=e.target.closest('form[data-form]');if(!f)return;e.preventDefault();
    const values=Object.fromEntries(new FormData(f)), kind=f.dataset.form;
    if(kind==='create-project'){
      const name=String(values.name||'').trim();if(!name)return;if(allProjects().some(p=>p.name.toLowerCase()===name.toLowerCase())){toast('Tên dự án đã tồn tại');return}
      state.projects.push({id:'P-'+Date.now(),name,description:values.requirements,status:'Planning',progress:0,url:values.url,mode:values.mode,kind:values.kind});state.selectedProject=name;save();f.reset();go('projects');toast('Đã tạo dự án demo');return
    }
    if(kind==='new-task'){const title=String(values.title||'').trim();if(!title)return;state.tasks.push({id:'TASK-'+(Date.now().toString().slice(-7)),title,agent:values.agent,status:'todo',priority:values.priority});save();closeModal();renderTasks();toast('Đã tạo task demo');return}
    if(kind==='chat'){const text=String(values.message||'').trim();if(!text)return;state.messages.push({project:state.selectedProject,text,time:new Date().toLocaleTimeString('vi-VN',{hour:'2-digit',minute:'2-digit'})});save();f.reset();renderMessages();toast('Đã lưu tin nhắn demo; không gọi AI.');return}
    if(kind==='login'){f.reset();go('dashboard');toast('Đã vào workspace demo; không xác thực thật.');return}
    if(kind==='setup'){state.forms.setup=values;save();go('dashboard');toast('Đã lưu thiết lập demo');return}
    if(kind==='task-detail'){const t=state.tasks.find(x=>x.id===state.selectedTask);if(t){t.agent=values.agent;t.priority=values.priority;t.status={'To do':'todo','In progress':'progress','Done':'done'}[values.status];save();toast('Đã lưu task demo')}return}
    if(kind==='noop'){return}
    if(kind==='appearance'){state.theme=values.theme.toLowerCase();applyTheme();if(values.language==='English')toast('English là tùy chọn giao diện mẫu; phần nội dung vẫn là tiếng Việt.')}
    const fv={...values};$$('input[type=checkbox]',f).forEach(c=>fv[c.name]=c.checked);delete fv.password;
    if(kind==='settings'){fv.deploy=false;f.elements.deploy.checked=false}
    if(kind==='accounts'){fv.fallback=false;f.elements.fallback.checked=false}
    state.forms[formKey(f)]=fv;const persisted=save();toast(persisted?'Đã lưu cấu hình demo':'Đã lưu trong phiên hiện tại (localStorage không khả dụng)');
  });
  document.addEventListener('dragstart',e=>{const t=e.target.closest('[data-task]');if(t){dragged=t.dataset.task;e.dataTransfer.setData('text/plain',dragged);e.dataTransfer.effectAllowed='move'}});
  document.addEventListener('dragover',e=>{if(e.target.closest('[data-column]')){e.preventDefault();e.dataTransfer.dropEffect='move'}});
  document.addEventListener('drop',e=>{const c=e.target.closest('[data-column]');if(c&&dragged){e.preventDefault();moveTask(dragged,c.dataset.column);dragged=null}});
  document.addEventListener('dragend',()=>{dragged=null});
  document.addEventListener('keydown',e=>{if(e.key==='Escape')closeModal();if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='k'){e.preventDefault();searchModal()}});
  window.addEventListener('hashchange',()=>{if(standalone)selectPage()});
  if(state.read)$$('.notify-dot').forEach(e=>e.classList.add('hide'));
  selectPage();bindLinks();
})();
