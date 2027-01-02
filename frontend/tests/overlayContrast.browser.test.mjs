// Selkeä's contrast rules in the windows, dialogs and menus (owner 2027-01-02):
// text and placeholders at least 4.5:1 (large text and icons 3:1), and the row
// that Enter acts on has an edge or a fill of at least 3:1. Each opens in the real
// app and is measured in every theme. Disabled controls are left out, as in WCAG.
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {readdirSync,readFileSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const root=fileURLToPath(new URL('..',import.meta.url)),dir=join(root,'src/themes'),port=5618
const themes=[...new Set(readdirSync(dir).filter(f=>f.endsWith('.css')).flatMap(f=>[...readFileSync(join(dir,f),'utf8').matchAll(/\[data-theme="([a-z0-9-]+)"\]/g)].map(m=>m[1])))]
const init=()=>{
  if(window!==window.top)return
  window.L=new Map();window.S=[]
  window.runtime=new Proxy({},{get:(_,k)=>k==='EventsOnMultiple'?(n,f)=>{window.L.set(n,[...(window.L.get(n)||[]),f]);return()=>{}}:k==='EventsEmit'?(n,s)=>{if(n==='native-menu:state')window.S.push(s)}:()=>Promise.resolve()})
  const folder=(accountId,id,name,path,type='folder',children=[])=>({folder:{id,accountId,name,path,type,unreadCount:2,totalCount:5},children})
  const tree={demo:[folder('demo','inbox','Inbox','inbox','inbox'),folder('demo','sent','Sent','sent','sent'),folder('demo','drafts','Drafts','drafts','drafts'),folder('demo','trash','Trash','trash','trash'),folder('demo','misc','misc','misc','folder',[folder('demo','bis','bisnes','misc/bisnes')])],other:[folder('other','in2','Inbox','inbox','inbox'),folder('other','o1','Bills','bills')]}
  const all=Object.values(tree).flat().map(t=>t.folder)
  const acc=['demo','other'].map(id=>({id,name:id,email:`${id}@example.test`,type:'imap',enabled:true,color:'#2563eb'}))
  const data={GetAppInfo:{name:'Postilaatikko',version:'2026.11.22.1',build:'abc',website:'https://example.test'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetWindowDecorationStatus:{effective_mode:'native'},IsReady:true,GetThemeMode:'dark',GetDarkComposerBody:!location.hash.includes('light-paper'),GetLanguage:'en',GetMessageListDensity:'standard',GetUnifiedFolderCount:3,GetMarkAsReadDelay:-1,GetAccounts:acc,GetFolders:all,
    GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'},GetSmartNotificationSettings:{enabled:true,rules:[{id:'r1',action:'mute',scope:'domain',match:'a.example.test'}]},
    GetFilterRules:[{id:'f1',name:'Rule one',enabled:true,fromContains:['a@example.test'],actionArchive:true}],ListExtensions:[],ListEnabledExtensions:[],GetProofreaderStatus:{installed:true,enabled:true,error:'',path:'',appVersion:'1.2.0'},GetOAuthCredsChoices:{configId:'google-mail',choices:[{id:'custom',label:'Custom'}],current:'custom',hasUserOverride:false},GetMacOSContactsStatus:'authorized',GetMailboxServiceEndpoint:'https://palvelin.example.test',GetMailboxServiceStatus:{connected:true},GetPhones:{problem:'',phones:[]},GetSpellcheckLanguages:['en'],GetIdentities:[{id:'i1',accountId:'demo',name:'Demo',email:'demo@example.test',isDefault:true}]}
  const ids=['m1','m2','m3'],date=i=>new Date(Date.UTC(2026,10,20,12-i)).toISOString()
  const own={GetFolderTree:id=>tree[id]||[],
    GetUnifiedFolderConversations:()=>ids.map((id,i)=>({threadId:`t-${id}`,accountId:i?'other':'demo',folderId:i?'in2':'inbox',subject:`Subject ${id}`,snippet:'Fixture text of the message',latestDate:date(i),messageCount:1,unreadCount:i?0:1,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:[id]})),
    GetConversation:(...a)=>{const t=a.find(x=>/^t-/.test(x)),id=t.slice(2);return {threadId:t,subject:`Subject ${id}`,messages:[{id,accountId:'demo',folderId:'inbox',threadId:t,subject:`Subject ${id}`,fromName:'Fixture sender',fromEmail:'fixture@example.test',toList:'[{"name":"Demo","email":"demo@example.test"}]',ccList:'[]',date:date(0),bodyHtml:'<p>Body</p>',bodyText:'Body',isRead:true,bodyFetched:true}]}},
    ResolveMailActionTarget:t=>t.messages.map(r=>r.messageId),GetMessageSource:()=>'From: a@example.test\nSubject: x\n\nBody',
  }
  const backend=new Proxy({},{get:(_,k)=>async(...a)=>k in own?own[k](...a):k in data?data[k]:/^(Get|List)/.test(k)?[]:null})
  window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(o,a)=>backend[o](...a)}}}
}
const measure=({themes,scope})=>{
  const cv=document.createElement('canvas');cv.width=cv.height=1;const ctx=cv.getContext('2d',{willReadFrequently:true})
  const cache=new Map()
  const px=c=>{let v=cache.get(c);if(!v){ctx.clearRect(0,0,1,1);ctx.fillStyle=c;ctx.fillRect(0,0,1,1);const d=ctx.getImageData(0,0,1,1).data;v=[d[0],d[1],d[2],d[3]/255];cache.set(c,v)}return v}
  const over=(b,[r,g,bl,a])=>[b[0]*(1-a)+r*a,b[1]*(1-a)+g*a,b[2]*(1-a)+bl*a]
  const lum=rgb=>rgb.map(v=>v/255).map(v=>v<=0.04045?v/12.92:((v+0.055)/1.055)**2.4).reduce((s,v,i)=>s+v*[0.2126,0.7152,0.0722][i],0)
  const ratio=(a,b)=>{const [h,l]=[lum(a),lum(b)].sort((x,y)=>y-x);return Math.round((h+.05)/(l+.05)*100)/100}
  const roots=[...document.querySelectorAll(scope)].filter(e=>e.getClientRects().length&&getComputedStyle(e).visibility!=='hidden')
  const nodes=new Set()
  for(const root of roots)for(const e of [root,...root.querySelectorAll('*')]){
    if(!e.getClientRects().length)continue
    const own=[...e.childNodes].some(n=>n.nodeType===3&&n.textContent.trim())
    if((own||e.matches('svg,input,textarea,[role=switch],[role=checkbox]'))&&!e.closest('.sr-only,:disabled,[aria-disabled=true],[data-disabled],[aria-hidden=true]:not(svg)')&&!(e.matches('svg')&&e.closest('.animate-spin')))nodes.add(e)
  }
  const res=[]
  for(const theme of themes){
    document.documentElement.dataset.theme=theme;document.documentElement.classList.toggle('dark',getComputedStyle(document.documentElement).colorScheme.includes('dark'))
    for(const e of nodes){
      const chain=[];for(let n=e;n;n=n.parentElement)chain.unshift(n)
      let bg=[255,255,255],op=1
      for(const n of chain){const s=getComputedStyle(n);bg=over(bg,px(s.backgroundColor));op*=Number(s.opacity)}
      const s=getComputedStyle(e),kind=e.matches('svg')?'icon':'text';let c=px(s.color);c=[c[0],c[1],c[2],c[3]*op]
      if(e.matches('input,textarea')&&e.placeholder){const pc=getComputedStyle(e,'::placeholder'),q=px(pc.color),g=ratio(over(bg,[q[0],q[1],q[2],q[3]*op*Number(pc.opacity)]),bg);if(g<4.5)res.push({theme,kind:'placeholder',got:g,cls:e.className.slice(0,110),tag:'input',text:e.placeholder.slice(0,40),parent:''});if(!e.value)continue}
      const big=parseFloat(s.fontSize)>=24||parseFloat(s.fontSize)>=18.6&&Number(s.fontWeight)>=700
      const got=ratio(over(bg,c),bg),need=kind==='icon'||big?3:4.5
      if(got<need)res.push({theme,kind,got,cls:String(e.getAttribute('class')||'').slice(0,110),tag:e.tagName.toLowerCase(),text:(e.matches('svg')?(e.closest('button,a')?.getAttribute('aria-label')||e.closest('button,a,[role]')?.textContent||'').trim():(e.value||e.textContent).trim()).slice(0,40),parent:String(e.parentElement?.getAttribute('class')||'').slice(0,90)})
    }
  }
  for(const theme of themes){document.documentElement.dataset.theme=theme
    for(const e of document.querySelectorAll('[role=menu] [data-highlighted],[role=option][data-highlighted],[role=listbox] [aria-selected=true]')){const row=e.closest('[data-folder-id]')||e
      const st=n=>{let b=[255,255,255];const c=[];for(let x=n;x;x=x.parentElement)c.unshift(x);for(const x of c)b=over(b,px(getComputedStyle(x).backgroundColor));return b}
      const o=getComputedStyle(row),f=st(row),b=st(row.parentElement),edge=Math.max(ratio(f,b),parseFloat(o.outlineWidth)>=1&&o.outlineStyle!=='none'?ratio(over(f,px(o.outlineColor)),b):1);if(edge<3)res.push({theme,kind:'target row',got:edge,cls:String(row.className).slice(0,60),tag:'',text:row.textContent.trim().slice(0,30),parent:''})}}
  return {n:nodes.size,res}
}
const overlay='[role=dialog],[role=alertdialog],[role=menu],[role=listbox],.settings-window'
// The menu bar's way in: the same handlers as the buttons and keys.
const menu=async(page,id)=>{await page.waitForTimeout(150);await page.waitForFunction(id=>window.S.at(-1)?.enabled.includes(id),id);await page.evaluate(id=>{for(const f of window.L.get('native-menu:invoke'))f({...window.S.at(-1),id})},id)}
const settings=i=>async page=>{await menu(page,'app.preferences');await page.locator('.settings-window [role=tab]').nth(i).click()}
const cases={
  'move dialog':page=>menu(page,'mail.moveTo'),
  'message menu':async page=>{await page.locator('[data-conversation-row]').first().click({button:'right'});await page.locator('[role=menu]').waitFor();await page.keyboard.press('ArrowDown')},
  'command palette':async page=>{await page.keyboard.press('Control+k');await page.waitForTimeout(300);await page.keyboard.type('mail')},
  'account list':async page=>{await menu(page,'mail.moveTo');await page.getByRole('dialog').locator('[aria-haspopup=listbox]').click()},
  ...Object.fromEntries([['shortcuts','app.shortcuts'],['about','app.about'],["what's new",'app.whatsNew'],['snooze','mail.snooze'],['filter editor','mail.createFilter'],['message source','viewer.source'],['undo history','edit.history'],['delete for good','mail.deletePermanently']].map(([name,id])=>[name,page=>menu(page,id)])),
  'composer':page=>menu(page,'app.compose'),
  'composer, light paper':async page=>{await menu(page,'app.compose');await page.locator('[data-composer-root] [contenteditable=true]').first().click();await page.keyboard.type('Plain text')},
  'send later':async page=>{await menu(page,'app.compose');await menu(page,'composer.sendLater')},
  ...Object.fromEntries([0,1,2,3,4,5,6].map(i=>[`settings, pane ${i+1}`,settings(i)])),
  'add account':async page=>{await settings(6)(page);await page.getByRole('button',{name:/add.*account/i}).first().click()},
}
test('windows, dialogs and menus stay readable in every theme',{skip:!browserModule,timeout:180000},async()=>{
  assert.ok(themes.length>20,'the themes were found')
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'overlayContrast'),server:{host:'127.0.0.1',port,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  const only=process.env.POSTI_ONLY,queue=Object.entries(cases).filter(([name])=>!only||name.includes(only)),problems=[]
  try{
    await Promise.all([0,1,2,3].map(async()=>{for(let next;(next=queue.shift());){
      const [name,open]=next,page=await browser.newPage({viewport:{width:1280,height:900}});page.setDefaultTimeout(20000)
      await page.addInitScript(init);await page.goto(`http://127.0.0.1:${port}/${name.includes('light paper')?'#light-paper':''}`,{waitUntil:'domcontentloaded'})
      await page.locator('[data-conversation-row]').nth(2).waitFor({timeout:60000})
      await page.locator('[data-conversation-row]').first().click();await page.getByRole('heading',{name:'Subject m1'}).first().waitFor()
      await page.addStyleTag({content:'*{transition:none!important;animation:none!important}'})
      const scope=name.startsWith('composer')?'[data-composer-root]':overlay
      try{await open(page);await page.waitForFunction(scope=>[...document.querySelectorAll(scope)].some(e=>e.getClientRects().length),scope)}catch(e){throw new Error(`${name} did not open`,{cause:e})}
      await page.waitForTimeout(600)
      const {n,res}=await page.evaluate(measure,{themes,scope})
      assert.ok(n>2,`${name}: nothing was measured`)
      const seen=new Map();for(const r of res){const key=`${name}: ${r.kind} "${r.text}" ${r.cls}`;const was=seen.get(key);if(!was||r.got<was.got)seen.set(key,{got:r.got,theme:r.theme,themes:(was?.themes??0)+1});else was.themes++}
      for(const [key,r] of seen)problems.push(`${key}: ${r.got}:1 in ${r.theme}, ${r.themes} themes`)
      await page.close()
    }}))
    assert.deepEqual(problems,[])
  }finally{await browser.close();await server.close()}
})
