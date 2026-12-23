import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// The view bar (Kaikki | Lukemattomat | Myöhemmin) is the list's main control.
// Finnish names are long. In every window the app allows (360 px and up, main.go)
// and with the list at its narrowest, all three stay side by side with their
// names whole; the counts show only where there is room (app.css).
test('the view bar fits the list pane with long names and large counts',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'viewBarFit'),server:{host:'127.0.0.1',port:5211,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.addInitScript(()=>{
      localStorage.setItem('postilaatikko:context-pane-auto-hide','false')
      window.listeners=new Map();window.states=[];window.backendCalls=[]
      window.runtime=new Proxy({}, {get:(_,key)=>key==='EventsOnMultiple'?(name,callback)=>{const list=window.listeners.get(name)||[];list.push(callback);window.listeners.set(name,list);return()=>window.listeners.set(name,list.filter(cb=>cb!==callback))}:key==='EventsEmit'?(name,state)=>{if(name==='native-menu:state')window.states.push(state)}:()=>Promise.resolve()})
      window.data={};const data=window.data;Object.assign(data,{GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetComposeMode:{accountId:'demo',mode:'new'},GetWindowDecorationStatus:{effective_mode:'native'},DraftHistoryTree:{nodes:[],draftKey:'fixture',headNodeId:''},IsReady:true,GetThemeMode:'dark',GetLanguage:'fi',GetAccounts:[{id:'demo',name:'Demo',email:'demo@example.test',type:'imap',enabled:true}],GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox',sidebarWidth:1,listWidth:1},GetUnifiedFolderCount:12345,GetUnifiedFolderConversations:[{threadId:'thread1',accountId:'demo',folderId:'inbox',subject:'Fixture subject',snippet:'Fixture snippet',latestDate:new Date().toISOString(),messageCount:1,unreadCount:0,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:['m1']}]})
      const backend=new Proxy({}, {get:(_,key)=>(...args)=>{window.backendCalls.push([key,args]);return Promise.resolve(key==='ResolveMailActionTarget'?args[0].messages.map(message=>message.messageId):key in data?data[key]:key.startsWith('Get')||key.startsWith('List')?[]:null)}})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(operation,args)=>backend[operation](...args)}}}
    })
    await page.goto('http://127.0.0.1:5211',{waitUntil:'domcontentloaded'})
    await page.locator('[data-mail-row-key]').first().waitFor({timeout:30000})
    // The Mac's own font on a Mac. Elsewhere the default differs from machine to
    // machine, so use one with known widths (Arial, or Liberation Sans in CI).
    if(process.platform!=='darwin') await page.addStyleTag({content:'[data-list-view-bar] *{font-family:Arial,"Liberation Sans"!important}'})
    const bar=page.locator('[data-list-view-bar]')
    for(const width of [360,480,640,1280]){
      await page.setViewportSize({width,height:900})
      await page.waitForTimeout(300)
      const counts=bar.locator('[data-view-count]');await counts.nth(1).waitFor({state:'attached',timeout:5000})
      assert.equal(await counts.first().isVisible(),width===480||width===640,`counts at ${width}px`)
      const seen=await bar.evaluate(el=>({
        right:el.getBoundingClientRect().right,pane:el.closest('[data-pane="messageList"]').getBoundingClientRect().right,scroll:el.scrollWidth-el.clientWidth,
        views:[...el.querySelectorAll('button')].map(b=>{const r=b.getBoundingClientRect(),name=document.createRange();name.selectNodeContents(b.firstChild);return{name:b.firstChild.textContent,top:r.top,left:r.left,right:r.right,cut:Math.round(name.getBoundingClientRect().right-(r.right-parseFloat(getComputedStyle(b).paddingRight)))}}),
      }))
      const at=`at ${width}px: ${JSON.stringify(seen)}`
      assert.deepEqual(seen.views.map(v=>v.name),['Kaikki','Lukemattomat','Myöhemmin'],at)
      assert.ok(seen.scroll<=1&&seen.right<=seen.pane+1,`the bar overflows ${at}`)
      for(const [n,view] of seen.views.entries()){
        assert.ok(view.cut<=1,`"${view.name}" is cut ${at}`)
        assert.ok(view.right<=seen.right+1,`"${view.name}" is outside the bar ${at}`)
        if(n) assert.ok(view.top===seen.views[0].top&&view.left>=seen.views[n-1].right-1,`"${view.name}" is not beside the previous one ${at}`)
      }
    }
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
