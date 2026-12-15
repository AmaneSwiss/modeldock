'use strict'
const $ = id => document.getElementById(id)
const count = n => n.toLocaleString(i18n.locale)
let number = new Intl.NumberFormat(i18n.locale, {notation:'compact',maximumFractionDigits:1})
const directionSafe = text => '\u2066'+text+'\u2069'
const sizes = n => {
  let i = 0
  while (n >= 1024 && i < 4) { i++; n /= 1024 }
  return directionSafe(n.toLocaleString(i18n.locale,{maximumFractionDigits:i ? 1 : 0}) + ' ' + ['B','KiB','MiB','GiB','TiB'][i])
}
function el(tag, text, cls) {
  const node = document.createElement(tag)
  node.textContent = text
  if (cls) node.className = cls
  return node
}
function empty(id) {
  const node = el('div',t(id),'empty')
  node.dataset.i18n=id
  return node
}
function errorText(message) {
  if (!message) return ''
  if (message.startsWith('Access denied.')) return t('denied')
  if (message.startsWith('Invalid destination')) return t('invalidFolder')
  if (message.startsWith('Select one complete')) return t('invalidModel')
  if (message.startsWith('Failed to fetch') || message.startsWith('NetworkError') || message.startsWith('Backend is unreachable')) return t('network')
  return t('error')+' · '+message
}
let lastError
function report(error) {
  lastError=error
  $('notice').hidden = !error
  $('notice').textContent = errorText(error?.message)
}
function button(text, fn) {
  const b = el('button',text)
  b.onclick = async () => {
    b.disabled = true
    try { await fn(b) } catch(e) { report(e) } finally { b.disabled = false }
  }
  return b
}
let state, repo, manifest, active, searchID=0, fileID=0, importID, results
let selected = new Set()
async function api(path, body, raw=false) {
  const headers = {}
  const token = sessionStorage.getItem('admin')
  if (token) headers.Authorization = 'Bearer '+token
  if (body) headers['Content-Type']='application/json'
  const res = await fetch(path,{headers,method:body?'POST':'GET',body:JSON.stringify(body)})
  if (res.status===401 && !$('login').open) $('login').showModal()
  if (!res.ok) {
    const err = await res.json().catch(()=>({}))
    throw Error(err.error?.message || 'HTTP '+res.status)
  }
  return raw ? res : res.json()
}
$('lock').onclick=()=>$('login').showModal()
$('auth').onsubmit=e=>{
  e.preventDefault()
  sessionStorage.setItem('admin',$('password').value.trim())
  location.reload()
}
$('logout').onclick=()=>{sessionStorage.removeItem('admin');location.reload()}
function show(tab) {
  active=tab
  document.title = 'ModelDock · ' + t(tab==='api'?'models':tab)
  report(null)
  for (const b of document.querySelectorAll('[data-tab]')) {
    const current = tab===b.dataset.tab
    $(b.dataset.tab).hidden=!current
    b.classList.toggle('active',current)
    b.setAttribute('aria-pressed',current)
  }
  if(tab==='api') listModels().catch(report)
  if(tab==='library') refresh().catch(report)
  if(tab==='catalog' && !searchID) search()
}
for (const b of document.querySelectorAll('[data-tab]')) b.onclick=()=>show(b.dataset.tab)
$('discover').onclick=()=>show('catalog')
$('search').onsubmit=e=>{e.preventDefault();search()}
$('gguf').onchange=()=>search()
const repoStats = item => '↓ '+number.format(item.downloads)+' '+t('downloads')+' · ♡ '+number.format(item.likes)
async function search(){
  const id=++searchID
  fileID++
  report(null)
  repo=manifest=results=null
  selected.clear()
  summary()
  $('repos').replaceChildren(empty('searching'))
  $('total').textContent=''
  $('source').hidden=true
  $('repoTitle').textContent=t('files')
  $('files').replaceChildren(empty('pick'))
  try {
    const q=new URLSearchParams({q:$('query').value,gguf:$('gguf').checked?'1':'0'})
    const items=await api('/manage/search?'+q)
    if (searchID!==id) return
    results=items
    $('total').textContent=t('results')+' · '+count(items.length)
    $('repos').replaceChildren()
    if (!items.length) $('repos').append(empty('noResults'))
    for(const item of items){
      const b=el('button','','repo')
      b.append(el('strong',item.id),el('small',repoStats(item)))
      b.onclick=()=>choose(item.id,b)
      $('repos').append(b)
    }
    $('repos').scrollTop=0
    if(items.length) choose(items[0].id,$('repos').firstElementChild)
  } catch(e){if(searchID===id){$('repos').replaceChildren(empty('searchFailed'));report(e)}}
}
async function choose(id,b){
  const request=++fileID
  report(null)
  document.querySelector('.selected')?.classList.remove('selected')
  b.classList.add('selected')
  repo=id
  manifest=null
  $('source').href='https://huggingface.co/'+id
  $('source').hidden=false
  $('repoTitle').textContent=id
  $('filter').value=''
  $('files').replaceChildren(empty('loading'))
  selected.clear()
  summary()
  try{
    const result=await api('/manage/files?repo='+encodeURIComponent(id))
    if(request!==fileID)return
    result.siblings.sort((a,b)=>Number(/\.gguf$/i.test(b.rfilename))-Number(/\.gguf$/i.test(a.rfilename)) || a.rfilename.localeCompare(b.rfilename))
    manifest=result
    renderFiles()
    $('files').scrollTop=0
  }catch(e){if(request===fileID){$('files').replaceChildren(empty('unavailable'));report(e)}}
}
const visible=()=>manifest?.siblings.filter(f=>f.rfilename.toLowerCase().includes($('filter').value.toLowerCase()))||[]
function exists(f){return state.jobs.some(j=>j.name===f.rfilename&&j.repo===repo&&(j.revision===manifest.sha||j.next?.revision===manifest.sha||f.lfs?.sha256&&f.lfs.sha256===j.digest||f.blobId&&f.blobId===j.blobId))}
function summary(){
  const total=[...selected].reduce((a,f)=>a+f.size,0)
  $('summary').textContent=t('selected')+' · '+count(selected.size)+' · '+sizes(total)
  $('download').disabled=!selected.size
  $('all').textContent=visible().some(f=>!exists(f)&&!selected.has(f))?t('select'):t('deselect')
}
function renderFiles(){
  const list=visible()
  $('files').replaceChildren()
  if(!list.length)$('files').append(empty('noFiles'))
  for(const f of list){
    const label=el('label','','file')
    const check=document.createElement('input')
    check.type='checkbox'
    check.disabled=exists(f)
    check.checked=check.disabled||selected.has(f)
    check.onchange=()=>{if(check.checked)selected.add(f);else selected.delete(f); summary()}
    label.append(check,el('bdi',f.rfilename),el('small',check.disabled?t('library'):sizes(f.size)))
    $('files').append(label)
  }
  summary()
}
$('filter').oninput=renderFiles
$('all').onclick=()=>{
  const list=visible().filter(f=>!exists(f))
  const add=list.some(f=>!selected.has(f))
  for(const f of list)if(add)selected.add(f);else selected.delete(f)
  renderFiles()
}
$('folder').value=localStorage.getItem('folder')||'library'
$('download').onclick=async()=>{
  const folder=$('folder').value.trim()
  const request=fileID
  $('download').disabled=true
  try{
    await api('/manage/downloads',{repo,revision:manifest.sha,folder,autoUpdate:$('autoNew').checked,files:[...selected].map(f=>f.rfilename)})
    localStorage.setItem('folder',folder)
    if(request===fileID){selected.clear();await refresh();renderFiles();show('library')}
  }catch(e){report(e)}finally{summary()}
}
const statuses={'update-queued':'updateQueued','import-queued':'importQueued'}
async function change(id,action,body={}){
  report(null)
  await api('/manage/jobs/'+id+'/'+action,body)
  await refresh()
}
$('importForm').onsubmit=e=>{
  e.preventDefault()
  $('importDialog').close()
  change(importID,'import',{model:$('alias').value}).catch(report)
}
$('cancel').onclick=()=>$('importDialog').close()
function copy(label,value){
  return button(label,async b=>{
    try{await navigator.clipboard.writeText(value);b.textContent=t('copied');setTimeout(()=>b.textContent=label,1500)}
    catch{window.prompt(t('copyHint'),value)}
  })
}
$('scan').onclick=async()=>{
  $('scan').disabled=true
  report(null)
  try{await api('/manage/check',{});await refresh()}catch(e){$('scan').disabled=false;report(e)}
}
const timestamp=seconds=>new Date(seconds*1000).toLocaleString(i18n.locale)
function updateControls(j,row,actions){
  const gguf=/\.gguf$/i.test(j.name)
  if(j.blocked){
    row.append(el('p',t('blocked')+' · '+j.blocked,'error'))
    return
  }
  if(gguf && j.verifiedAt)row.append(el('p',t('verified')+' · '+timestamp(j.verifiedAt),'verified'))
  if(j.checkError)row.append(el('p',t('updateFailed')+' · '+j.checkError,'error'))
  else if(j.next){
    row.append(el('p',t('revision')+' '+directionSafe(j.next.revision.slice(0,10))+' · '+sizes(j.next.size),'available'))
    if(j.status==='ready')actions.append(button(t('updateNow'),()=>change(j.id,'update')))
    if(j.status==='updating'){
      const p=document.createElement('progress')
      p.max=j.next.size;p.value=j.updateDone||0
      row.append(p,el('small',sizes(p.value)+' / '+sizes(p.max)+' · '+t('keep')))
    }
  }else if(j.checkedAt)row.append(el('p',t('checked')+' '+timestamp(j.checkedAt)))
  else row.append(el('p',t('unchecked')))
  const label=el('label','','check option')
  const box=document.createElement('input')
  box.type='checkbox'
  box.checked=j.autoUpdate
  box.disabled=j.status==='updating'
  box.onchange=async()=>{
    box.disabled=true
    try{await change(j.id,'auto',{enabled:box.checked})}
    catch(e){box.checked=j.autoUpdate;box.disabled=false;report(e)}
  }
  label.append(box,t('autoUpdate'))
  row.append(label)
}
function renderJobs(){
  const jobs=state.jobs
  $('scan').disabled=state.checking||!jobs.some(j=>j.digest)
  $('scan').textContent=state.checking?t('checking'):t('check')
  const seconds=state.intervalSeconds
  const [unit,divisor]=seconds>=3600?['hour',3600]:seconds>=60?['minute',60]:['second',1]
  const cadence=new Intl.NumberFormat(i18n.locale,{style:'unit',unit,unitDisplay:'short'}).format(seconds/divisor)
  const changes=jobs.filter(j=>j.next && !j.blocked).length
  $('schedule').textContent=(seconds?t('schedule',{time:cadence}):t('manual'))+' · '+t('updates')+' · '+count(changes)
  $('storage').textContent=state.root
  $('size').textContent=sizes(jobs.reduce((a,j)=>a+j.done,0))
  $('jobs').replaceChildren()
  if(!jobs.length)$('jobs').append(empty('empty'))
  for(const j of [...jobs].reverse()){
    const row=el('div','','job')
    const header=el('div','','row')
    header.append(el('strong',j.name),el('span',t(j.blocked?'blocked':statuses[j.status]||j.status),j.blocked?'badge error':'badge'))
    row.append(header,el('p',j.path,'path'))
    if(!j.digest){
      const p=document.createElement('progress')
      p.max=j.size;p.value=j.done
      row.append(p,el('small',sizes(j.done)+' / '+sizes(j.size)))
    }
    if(j.error)row.append(el('p',errorText(j.error),'error'))
    if(!j.blocked && j.model && !j.error && j.status==='ready')row.append(el('p',t('imported',{model:j.model})))
    const actions=el('div','','actions')
    if(['queued','downloading'].includes(j.status))actions.append(button(t('pause'),()=>change(j.id,'pause')))
    if(['paused','failed'].includes(j.status))actions.append(button(t('resume'),()=>change(j.id,'retry')))
    if(j.digest)updateControls(j,row,actions)
    if(j.digest && !j.blocked){
      const url=location.origin+'/'+j.repo+'/resolve/'+j.revision+'/'+j.name.split('/').map(encodeURIComponent).join('/')
      actions.append(copy(t('latest'),url.replace('/resolve/'+j.revision+'/','/resolve/main/')),copy(t('pinned'),url),copy('SHA-256',j.digest))
      if(state.ollama && j.status==='ready' && /\.gguf$/i.test(j.name) && !/-\d{5}-of-\d{5}\.gguf$/i.test(j.name)){
        actions.append(button(t('importModel'),()=>{
          importID=j.id
          $('alias').value=j.name.split('/').pop().slice(0,-5).toLowerCase().replace(/[^a-z0-9._-]/g,'-').slice(0,91)
          $('importDialog').showModal()
        }))
      }
    }
    row.append(actions)
    $('jobs').append(row)
  }
}
async function refresh(){
  state=await api('/manage/state')
  $('root').textContent=state.root
  $('count').textContent=count(state.jobs.length)
  if(active==='library')renderJobs()
}
async function listModels(){
  report(null)
  const panel=$('endpoints')
  panel.replaceChildren(el('h2',t('compatible')),el('code',location.origin+'/v1'),el('p',t('clientHint')))
  if(state.ollama)panel.append(el('h2','Ollama'),el('code',location.origin),el('p',t('native')),el('code','/api/tags · /api/chat · /api/generate'))
  panel.append(el('h2',t('files')),el('code',location.origin+'/{owner}/{repo}/resolve/main/{file}'),el('p',t('latestHint')))
  panel.append(el('p',state.protected?t('bearer'):t('publicApi')))
  $('models').replaceChildren(empty('connecting'))
  const res=await api('/v1/models',undefined,true).catch(e=>{$('models').replaceChildren(el('div',errorText(e.message),'empty'));throw e})
  const out=await res.json()
  $('models').replaceChildren()
  for(const name of ['Ollama','Strata'])if(res.headers.get('X-ModelDock-'+name)==='error')$('models').append(el('div',t('offline',{name}),'empty'))
  if(!out.data.length)$('models').append(empty('noModels'))
  for(const m of out.data){
    const row=el('div','','model')
    row.append(el('code',m.id),copy(t('copyId'),m.id))
    $('models').append(row)
  }
}
$('refresh').onclick=()=>listModels().catch(report)
async function poll(){
  try{
    if(!document.hidden && !$('login').open){
      const old=state
      await refresh()
      if(active==='catalog' && manifest && (old.jobs.length!==state.jobs.length || old.jobs.some((j,i)=>j.revision!==state.jobs[i]?.revision||j.next?.revision!==state.jobs[i]?.next?.revision)))renderFiles()
    }
  }catch(e){report(e)}
  setTimeout(poll,state?.checking||state?.jobs.some(j=>['queued','downloading','importing','import-queued','updating','update-queued'].includes(j.status))?1500:5000)
}
document.addEventListener('localechange', () => {
  number = new Intl.NumberFormat(i18n.locale,{notation:'compact',maximumFractionDigits:1})
  if(lastError) report(lastError)
  if (!repo) $('repoTitle').textContent=t('files')
  if (results) {
    $('total').textContent=t('results')+' · '+count(results.length)
    document.querySelectorAll('.repo small').forEach((node,index)=>node.textContent=repoStats(results[index]))
  }
  if (manifest) renderFiles()
  else summary()
  if (!state) return
  $('count').textContent=count(state.jobs.length)
  if (active) document.title = 'ModelDock · ' + t(active==='api'?'models':active)
  if (active==='library') renderJobs()
  if (active==='api') listModels().catch(report)
})
if (!repo) $('repoTitle').textContent=t('files')
$('storage').textContent=t('files')
refresh().then(()=>{show('catalog');setTimeout(poll,3000)}).catch(report)
