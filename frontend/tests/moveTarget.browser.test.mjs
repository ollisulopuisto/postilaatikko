import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {readdirSync,readFileSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const root=fileURLToPath(new URL('..',import.meta.url))
const themesDir=join(root,'src/themes')
const themes=[...new Set(readdirSync(themesDir).filter(f=>f.endsWith('.css')).flatMap(f=>[...readFileSync(join(themesDir,f),'utf8').matchAll(/\[data-theme="([a-z0-9-]+)"\]/g)].map(m=>m[1])))]
// In "Move to folder" the row that Enter moves to must be plain to see (owner
// 2027-01-01): Selkeä's selected row, an accent fill and an outline of at least
// 3:1, in every theme. And it is a folder that matches the search, not its parent.
test('the folder that mail is about to move to is plain to see',{skip:!browserModule,timeout:120000},async()=>{
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'moveTarget'),server:{host:'127.0.0.1',port:5617,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.addInitScript(()=>{
      if(window!==window.top)return // not in a message's sandboxed frame
      window.runtime=new Proxy({},{get:(_,key)=>key==='EventsOnMultiple'?()=>()=>{}:()=>Promise.resolve()})
      window.moved=[]
      const folder=(id,name,path,type='folder',children=[])=>({folder:{id,accountId:'demo',name,path,type,unreadCount:0,totalCount:1},children})
      const folders=[folder('inbox','Inbox','inbox','inbox'),folder('misc','misc','misc','folder',[folder('bisnes','bisnes','misc/bisnes')]),folder('home','perhe','perhe','folder',[folder('b1','bisnes-auto','perhe/bisnes-auto'),folder('b2','bisnes-koti','perhe/bisnes-koti')])]
      const data={GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetWindowDecorationStatus:{effective_mode:'native'},IsReady:true,GetThemeMode:'dark',GetLanguage:'en',GetMessageListDensity:'standard',GetUnifiedFolderCount:1,GetMarkAsReadDelay:-1,GetFolders:folders.map(t=>t.folder),
        GetAccounts:['demo','other'].map(id=>({id,name:id,email:`${id}@example.test`,type:'imap',enabled:true})),
        GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'}}
      const own={
        GetFolderTree:id=>id==='demo'?folders:[{folder:{id:'o1',accountId:'other',name:'Bills',path:'bills',type:'folder',unreadCount:0,totalCount:1},children:[]}],
        GetUnifiedFolderConversations:()=>[{threadId:'t-m1',accountId:'demo',folderId:'inbox',subject:'Subject m1',snippet:'Fixture',latestDate:'2026-11-20T12:00:00Z',messageCount:1,unreadCount:1,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:['m1']}],
        ResolveMailActionTarget:target=>target.messages.map(ref=>ref.messageId),
        MoveToFolderWithUndo:(...args)=>{window.moved.push(args);return {operationId:'op'}},MoveFromFolderWithUndo:(...args)=>{window.moved.push(args);return {operationId:'op'}},
      }
      const backend=new Proxy({},{get:(_,key)=>async(...args)=>key in own?own[key](...args):key in data?data[key]:/^(Get|List)/.test(key)?[]:null})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(operation,args)=>backend[operation](...args)}}}
    })
    await page.goto('http://127.0.0.1:5617',{waitUntil:'domcontentloaded'})
    const row=page.locator('[data-conversation-row]').first();await row.waitFor({timeout:30000})
    await row.click({button:'right'});await page.getByRole('menuitem').filter({hasText:/^\s*Move to folder/i}).click()
    const dialog=page.getByRole('dialog');await dialog.locator('[data-folder-id="misc"]').waitFor()
    // Cmd/Ctrl+D goes through the accounts, and the mail list behind stays as it is.
    const accounts=()=>dialog.locator('[data-account-heading]').evaluateAll(all=>all.map(e=>e.dataset.accountHeading).join())
    const view=()=>page.locator('[data-list-view-bar] [aria-pressed=true]').evaluateAll(all=>all.map(e=>e.textContent.trim()).join())
    const viewBefore=await view();assert.notEqual(viewBefore,'')
    assert.equal(await accounts(),'demo,other')
    for(const [key,shown] of [['Control+d','demo'],['Control+d','other'],['Control+d','demo,other'],['Control+Shift+d','other'],['Control+Shift+d','demo'],['Control+Shift+d','demo,other']]){await page.keyboard.press(key);assert.equal(await accounts(),shown,key)}
    assert.equal(await view(),viewBefore,'the list behind the dialog did not change')
    assert.ok(await dialog.getByRole('searchbox').evaluate(e=>e===document.activeElement),'typing goes on in the search field')
    await dialog.getByRole('searchbox').fill('bis');await dialog.locator('[data-folder-id="b2"]').waitFor()
    await dialog.locator('[data-folder-id="b1"]').hover();await page.addStyleTag({content:'*{transition:none!important;animation:none!important}'})
    const target=()=>dialog.locator('[aria-selected=true]').evaluateAll(all=>all.map(o=>o.closest('[data-folder-id]').dataset.folderId))
    assert.deepEqual(await target(),['bisnes'],'the target is the first folder that matches, not its parent')

    const measured=await page.evaluate(themes=>{
      const canvas=document.createElement('canvas');canvas.width=canvas.height=1;const ctx=canvas.getContext('2d',{willReadFrequently:true})
      const paint=colours=>{ctx.clearRect(0,0,1,1);for(const c of colours){ctx.fillStyle=c;ctx.fillRect(0,0,1,1)}return [...ctx.getImageData(0,0,1,1).data].slice(0,3)}
      const lum=rgb=>rgb.map(v=>v/255).map(v=>v<=0.04045?v/12.92:((v+0.055)/1.055)**2.4).reduce((s,v,i)=>s+v*[0.2126,0.7152,0.0722][i],0)
      const ratio=(a,b)=>{const [hi,lo]=[lum(a),lum(b)].sort((x,y)=>y-x);return Math.round((hi+.05)/(lo+.05)*100)/100}
      const behind=el=>{const out=[];for(let e=el;e;e=e.parentElement)out.unshift(getComputedStyle(e).backgroundColor);return out}
      return themes.map(theme=>{
        document.documentElement.dataset.theme=theme
        const row=document.querySelector('[role=dialog] [aria-selected=true]').closest('[data-folder-id]'),hovered=document.querySelector('[role=dialog] [data-folder-id="b1"]')
        const list=behind(row.parentElement),fill=behind(row),s=getComputedStyle(row)
        const edge=parseFloat(s.outlineWidth)>=1&&s.outlineStyle!=='none'?paint([...fill,s.outlineColor]):paint(list)
        const text=[...row.querySelectorAll('[role=option] > span, [role=option] > span > span')].map(e=>ratio(paint([...fill,getComputedStyle(e).color]),paint(fill)))
        const h=getComputedStyle(hovered)
        const hoverText=[...hovered.querySelectorAll('[role=option] > span, [role=option] > span > span')].map(e=>ratio(paint([...behind(hovered),getComputedStyle(e).color]),paint(behind(hovered))))
        return {theme,edge:ratio(edge,paint(list)),text:Math.min(...text),hoverText:Math.min(...hoverText),sameAsHover:paint(fill).join()===paint(behind(hovered)).join()&&s.outlineStyle===h.outlineStyle}
      })
    },themes)
    assert.ok(themes.length>20,'the themes were found')
    assert.deepEqual(measured.filter(m=>m.edge<3),[],'the outline of the target is at least 3:1')
    assert.deepEqual(measured.filter(m=>m.sameAsHover),[],'the target does not look like the row under the mouse')
    assert.deepEqual(measured.filter(m=>m.text<4.5||m.hoverText<4.5),[],'the text stays readable')

    await page.keyboard.press('ArrowDown');assert.deepEqual(await target(),['home'],'the arrows still reach every folder')
    await page.keyboard.press('ArrowUp');await page.keyboard.press('Enter')
    await page.waitForFunction(()=>window.moved.length===1,null,{timeout:10000})
    assert.match(JSON.stringify(await page.evaluate(()=>window.moved[0])),/"bisnes"/)
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
