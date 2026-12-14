import {spawn} from 'node:child_process'
import {writeFileSync} from 'node:fs'
import assert from 'node:assert/strict'
import {once} from 'node:events'
import {setTimeout as sleep} from 'node:timers/promises'
const chrome = spawn(process.env.CHROMIUM || 'chromium',['--headless','--disable-gpu','--no-first-run','--disable-background-networking','--remote-debugging-port=0','--user-data-dir=/tmp/modeldock-browser-'+process.pid,'about:blank'])
const url = await new Promise((resolve,reject)=>{
  let output=''
  chrome.stderr.on('data', b=>{output+=b;let m=output.match(/DevTools listening on (ws:\/\/[^\s]+)/);if(m)resolve(m[1])})
  chrome.once('exit',()=>reject(Error(output.slice(-500))))
})
const ws=new WebSocket(url)
await once(ws,'open')
let num=0
const pending=new Map()
ws.onmessage=e=>{const m=JSON.parse(e.data);if(m.id&&pending.has(m.id)){pending.get(m.id)(m); pending.delete(m.id)}}
let sessionId
async function send(method,params={},id=sessionId){
  const reply=new Promise(resolve=>pending.set(++num,resolve))
  ws.send(JSON.stringify({method,params,id:num,sessionId:id}))
  const m=await reply
  if(m.error)throw Error(JSON.stringify(m.error))
  return m.result
}
async function js(expression){
 const data=await send('Runtime.evaluate',{expression,returnByValue:true,awaitPromise:true})
 if(data.exceptionDetails)throw Error(data.exceptionDetails.exception.description)
 return data.result.value
}
async function wait(expr){
 for(let i=0;i<100;i++){if(await js(expr))return;await sleep(100)}
 throw Error('Timeout '+expr)
}
const click=selector=>js('document.querySelector('+JSON.stringify(selector)+').click()')
const screen=(width,height)=>send('Emulation.setDeviceMetricsOverride',{width,height,mobile:false,deviceScaleFactor:1})
const photo=async name=>writeFileSync('/tmp/modeldock-'+name+'.png',Buffer.from((await send('Page.captureScreenshot')).data,'base64'))
const prefer=async value=>{await send('Emulation.setEmulatedMedia',{features:[{name:'prefers-color-scheme',value}]});await sleep(100)}
// Serve only the embedded UI files. All API requests use deterministic fixtures.
import {createServer} from 'node:http'
import {readFileSync} from 'node:fs'
const repo='example/'+ 'LongModelName'.repeat(6)
const name='subdirectory/'+'long-file-name-'.repeat(8)+'Q4_K_M.gguf'
const job={id:'example',repo,name,path:repo+'/'+name,revision:'a'.repeat(40),status:'ready',size:9000000000,done:9000000000,digest:'b'.repeat(64),verifiedAt:1797271394,model:'localmodel',next:{revision:'c'.repeat(40),size:9200000000}}
const fixtures={
 '/manage/state':{jobs:[job,{...job,name:'another.gguf',status:'downloading',digest:'',done:123456789}],intervalSeconds:86400,ollama:true,strata:true,protected:true,root:'/storage/'+repo},
 '/manage/search':[{id:repo,downloads:190000,likes:452}],
 '/manage/files':{sha:'d'.repeat(40),siblings:[{rfilename:name,size:1234567890},{rfilename:'weights.gguf',size:12345}]},
 '/v1/models':{data:[{id:'strata/'+repo}]}
}
const server=createServer((req,res)=>{
 const path=req.url.split('?')[0]
 if(fixtures[path])return res.end(JSON.stringify(fixtures[path]))
 if(!['/','/style.css','/translations.js','/i18n.js','/theme.js','/app.js'].includes(path)){res.writeHead(404);return res.end()}
 res.setHeader('Content-Type',(path==='/'?'text/html':path.endsWith('js')?'text/javascript':'text/css')+'; charset=utf-8')
 res.end(readFileSync('web'+(path==='/'?'/index.html':path)))
})
server.listen(0,'127.0.0.1')
await once(server,'listening')
const base='http://127.0.0.1:'+server.address().port
const errors=[]
function audit(){
 const doc=document.documentElement
 const issues=[]
 const ctx=document.createElement('canvas').getContext('2d')
 const inspect=part=>{
  const push=(msg,node)=>issues.push([doc.lang,innerWidth,part,msg,node.id||node.className||node.tagName,node.textContent.slice(0,30)])
  if(doc.scrollWidth>doc.clientWidth+1) push('page width',doc)
  for(const el of document.querySelectorAll('body *')){
   if(!el.offsetWidth||!el.clientWidth||['OPTION','SELECT','SVG','INPUT','PROGRESS'].includes(el.tagName)) continue
   const style=getComputedStyle(el)
   if(el.scrollWidth>el.clientWidth+2) push('horizontal '+(el.scrollWidth-el.clientWidth),el)
   if(el.scrollHeight>el.clientHeight+2 && style.overflowY==='hidden') push('vertical',el)
   if(el.hasAttribute('data-i18n')&&el.textContent!==t(el.dataset.i18n))push('untranslated',el)
  }
  for(const input of document.querySelectorAll('input[placeholder]')){
   if(!input.offsetWidth)continue
   const style=getComputedStyle(input)
   ctx.font=style.font
   const width=input.clientWidth-parseFloat(style.paddingLeft)-parseFloat(style.paddingRight)
   if(ctx.measureText(input.placeholder).width>width+1)push('clipped placeholder '+Math.ceil(ctx.measureText(input.placeholder).width-width),input)
  }
  for(const el of document.querySelectorAll('button,dialog[open],.language,.choices label')){
   if(!el.offsetWidth)continue
   const r=el.getBoundingClientRect()
   if(r.left < -1 || r.right>doc.clientWidth+1)push('off screen',el)
  }
 }
 return async function run(id){
  const select=document.querySelector('header select')
  select.value=id
  select.dispatchEvent(new Event('change'))
  if(doc.lang!==id||doc.dir!==(['ar','he','fa'].includes(id)?'rtl':'ltr'))throw Error('Wrong language '+id)
  show('catalog')
  if(!document.querySelector('.file input:checked'))throw Error('Lost file selection')
  inspect('catalog')
  for(const dialog of document.querySelectorAll('dialog')){
   dialog.showModal()
   inspect(dialog.id)
   dialog.close()
  }
  show('library')
  renderJobs()
  inspect('library')
  show('api')
  await listModels()
  inspect('api')
  show('catalog')
  return issues
 }
}
function missingGlyphs(){
 const c=document.createElement('canvas')
 c.width=100;c.height=80
 const ctx=c.getContext('2d',{willReadFrequently:true})
 const issues=[]
 const render=char=>{
  ctx.clearRect(0,0,100,80)
  ctx.fillText(char,10,50)
  return c.toDataURL()
 }
 for(const [id,dict] of Object.entries(translations)){
  c.lang=id
  ctx.font='25px '+getComputedStyle(document.body).fontFamily
  const unknown=render('\u0378')
  const blank=render(' ')
  const chars=new Set(Object.values(dict).join('')+'…·↗↓♡×')
  for(const char of chars){
   if(/[\s\p{Mark}\p{Cf}]/u.test(char))continue
   const glyph=render(char)
   if(glyph===unknown||glyph===blank)issues.push([id,char])
  }
 }
 return issues
}
try{
 const {targetId}=await send('Target.createTarget',{url:'about:blank'})
 sessionId=(await send('Target.attachToTarget',{targetId,flatten:true})).sessionId
 await send('Page.navigate',{url:base})
 await wait('document.querySelector(".file")!==null')
 await click('.file input')
 const langs=await js('Object.keys(translations)')
 await js('document.querySelector("#query").value="test";document.querySelector("#folder").value="custom"')
 const glyphs=await js('('+missingGlyphs.toString()+')()')
 console.log('Missing glyphs:',glyphs.length,glyphs.slice(0,15))
 for(const width of [320,375,414,768,861,961,1024,1151,1440]){
  await screen(width,width<500?680:900)
  for(const scheme of ['light','dark']){
  await prefer(scheme)
  for(const id of langs){
   const problems=await js('('+audit.toString()+')()('+JSON.stringify(id)+')')
   errors.push(...problems)
   if(process.env.PHOTOS && ((width===320&&['de','bn','th'].includes(id))||(width===1440&&['ar','ja','pl'].includes(id))))await photo(id+width)
  }
  console.log(width,scheme,langs.length+' locales checked')
  }
 }
 assert.equal(await js('document.querySelector("#query").value+document.querySelector("#folder").value'),'testcustom')
 await send('Page.reload')
 await wait('document.querySelector(".file")!==null')
 assert.equal(await js('document.documentElement.lang'),langs.at(-1))
 await js("const choice=document.querySelector('#login select');choice.value='auto';choice.dispatchEvent(new Event('change'))")
 assert.equal(await js('document.documentElement.dataset.language'),'auto')
 await js(`Object.defineProperty(navigator, 'languages', {configurable:true, value:['xx-ZZ','fr-CH']}); window.dispatchEvent(new Event('languagechange'))`)
 assert.equal(await js('document.documentElement.lang'),'fr')
 assert.equal(await js('i18n.locale'),'fr-CH')
 await js("choice.value='ar';choice.dispatchEvent(new Event('change'));window.dispatchEvent(new Event('languagechange'))")
 assert.equal(await js('document.documentElement.dir'),'rtl')
 assert.equal(await js('document.documentElement.lang'),'ar')
 if(errors.length)console.log('Layout problems:',errors.length,errors.slice(0,25))
 assert.equal(errors.length+glyphs.length,0)
}finally{
 server.close()
 sessionId=undefined
 await send('Browser.close').catch(()=>{})
 ws.close()
}
