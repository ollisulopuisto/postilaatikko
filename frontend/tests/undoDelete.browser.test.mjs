import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// Selkeä: what can be brought back is done at once with Undo, not asked first.
// Undo returns the same record: its id (favourites and pins point to it), its
// place in the order and its settings.
test('deleting a virtual folder or a filter rule happens at once and can be undone',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'undoDelete'),server:{host:'127.0.0.1',port:5419,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error',plugins:[{name:'undo-mount',resolveId:id=>id==='/undo-mount.js'?id:null,load:id=>id==='/undo-mount.js'?"export { mount } from 'svelte'":null}]})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.addInitScript(()=>{
      if(window!==window.top)return // not in a message's sandboxed frame
      localStorage.setItem('postilaatikko:context-pane-auto-hide','false')
      window.listeners=new Map();window.states=[];window.backendCalls=[]
      window.runtime=new Proxy({}, {get:(_,key)=>key==='EventsOnMultiple'?(name,callback)=>{const list=window.listeners.get(name)||[];list.push(callback);window.listeners.set(name,list);return()=>window.listeners.set(name,list.filter(cb=>cb!==callback))}:key==='EventsEmit'?(name,state)=>{if(name==='native-menu:state')window.states.push(state)}:()=>Promise.resolve()})
      window.data={};const data=window.data;Object.assign(data,{GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetComposeMode:{accountId:'demo',mode:'new'},GetWindowDecorationStatus:{effective_mode:'native'},DraftHistoryTree:{nodes:[],draftKey:'fixture',headNodeId:''},IsReady:true,GetThemeMode:'dark',GetLanguage:'fi',GetAccounts:[{id:'demo',name:'Demo',email:'demo@example.test',type:'imap',enabled:true}],GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'},GetUnifiedFolderCount:1,GetUnifiedFolderConversations:[{threadId:'thread1',accountId:'demo',folderId:'inbox',subject:'Fixture subject',snippet:'Fixture snippet',latestDate:new Date().toISOString(),messageCount:1,unreadCount:0,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:['m1']}]})
      window.vfs=[{id:'vf-a',name:'Kuitit',orderIndex:0,folderMode:'all',folderIds:[],searchQuery:'kuitti'},{id:'vf-b',name:'Laskut',orderIndex:1,folderMode:'custom',folderIds:['inbox'],readStatus:'unread',searchQuery:'lasku'},{id:'vf-c',name:'Matkat',orderIndex:2,folderMode:'all',folderIds:[],searchQuery:'matka'}]
      window.rules=['r1','r2','r3'].map((id,i)=>({id,name:`Rule ${id}`,enabled:i!==0,orderIndex:i,fromContains:[`${id}@example.test`],actionArchive:true}))
      const own={
        GetVirtualFolders:()=>[...window.vfs].sort((a,b)=>a.orderIndex-b.orderIndex),DeleteVirtualFolder:id=>{window.vfs=window.vfs.filter(v=>v.id!==id)},CreateVirtualFolder:v=>{if(window.failCreate)throw new Error('offline');window.vfs.push(JSON.parse(JSON.stringify(v)))},
        GetFilterRules:()=>[...window.rules].sort((a,b)=>a.orderIndex-b.orderIndex),DeleteFilterRule:id=>{if(window.failDelete)throw new Error('offline');window.rules=window.rules.filter(r=>r.id!==id)},
        // As in the backend: order 0 means "at the end".
        CreateFilterRule:r=>{if(window.failCreate)throw new Error('offline');const c=JSON.parse(JSON.stringify(r));if(!c.orderIndex)c.orderIndex=Math.max(-1,...window.rules.map(x=>x.orderIndex))+1;window.rules.push(c)},
        ReorderFilterRules:ids=>{ids.forEach((id,i)=>{window.rules.find(r=>r.id===id).orderIndex=i})},
      }
      const backend=new Proxy({}, {get:(_,key)=>(...args)=>{window.backendCalls.push([key,args]);if(key in own)return new Promise(resolve=>resolve(own[key](...args)));return Promise.resolve(key==='GetConversation'?{threadId:'thread1',subject:'Fixture subject',messages:[{id:'m1',accountId:'demo',folderId:'inbox',threadId:'thread1',subject:'Fixture subject',fromName:'Fixture sender',fromEmail:'fixture@example.test',toList:'[]',ccList:'[]',date:new Date().toISOString(),bodyHtml:'<p>Fixture body <a href="https://example.test/">fixture link</a></p>',bodyText:'Fixture body',isRead:true,bodyFetched:true}]}:key==='ResolveMailActionTarget'?args[0].messages.map(message=>message.messageId):key in data?data[key]:key.startsWith('Get')||key.startsWith('List')?[]:null)}})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(operation,args)=>backend[operation](...args)}}}
    })
    await page.goto('http://127.0.0.1:5419',{waitUntil:'domcontentloaded'})
    await page.locator('[data-mail-row-key]').first().waitFor({timeout:30000})
    const names=()=>page.evaluate(()=>[...window.vfs].sort((a,b)=>a.orderIndex-b.orderIndex).map(v=>v.id))
    const before=await page.evaluate(()=>JSON.stringify(window.vfs.find(v=>v.id==='vf-b')))
    await page.evaluate(()=>{const mac=/Mac/.test(navigator.platform);window.dispatchEvent(new KeyboardEvent('keydown',{key:'§',ctrlKey:!mac,metaKey:mac,bubbles:true,cancelable:true}))})
    const row=page.locator('[data-virtual-folder-row]').filter({hasText:'Laskut'})
    await row.waitFor({timeout:10000})
    const star=row.locator('button[aria-pressed]')
    if(await star.getAttribute('aria-pressed')!=='true') await star.click()
    const remove=row.getByRole('button',{name:'Poista',exact:true})
    await remove.focus();await page.keyboard.press('Enter')
    await page.getByText('Poistettu: Laskut',{exact:true}).waitFor({timeout:3000})
    assert.ok(await page.getByText('Poistettu: Laskut',{exact:true}).evaluate(e=>e.scrollWidth<=e.clientWidth+1),'the toast shows the whole text')
    assert.equal(await page.getByRole('alertdialog').count(),0,'nothing is asked first')
    assert.deepEqual(await names(),['vf-a','vf-c'])
    assert.equal(await row.count(),0,'the row is gone')
    // Starring something else before Undo saves the favourites without the
    // deleted folder; Undo must still bring its star back.
    await page.locator('[data-virtual-folder-row]').filter({hasText:'Matkat'}).locator('button[aria-pressed]').click()
    // A failed Undo says so and can be tried again.
    await page.evaluate(()=>{window.failCreate=true})
    await page.getByRole('button',{name:'Kumoa',exact:true}).click()
    await page.getByText(/Virtuaalikansion palauttaminen epäonnistui/).waitFor({timeout:3000})
    await page.evaluate(()=>{window.failCreate=false})
    await page.getByRole('button',{name:'Yritä uudelleen',exact:true}).click()
    await row.waitFor({timeout:3000})
    await row.locator('button[aria-pressed="true"]').waitFor({timeout:3000}).catch(()=>assert.fail('still a favourite'))
    assert.deepEqual(await names(),['vf-a','vf-b','vf-c'],'back in its place')
    const {createdAt:_c,updatedAt:_u,...after}=await page.evaluate(()=>window.vfs.find(v=>v.id==='vf-b'))
    for(const [key,value] of Object.entries(JSON.parse(before))) assert.deepEqual(after[key],value,key)

    await page.route('**/undo-fixture',route=>route.fulfill({contentType:'text/html',body:'<div id="fixture"></div>'}))
    await page.goto('http://127.0.0.1:5419/undo-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const {mount}=await import('/undo-mount.js')
      mount((await import('/src/lib/components/settings/FiltersTab.svelte')).default,{target:document.querySelector('#fixture')})
    })
    const order=()=>page.evaluate(()=>[...window.rules].sort((a,b)=>a.orderIndex-b.orderIndex).map(r=>`${r.id}:${r.enabled}`))
    const drop=page.getByRole('button',{name:'Poista suodatin',exact:true})
    await page.getByText('Rule r1',{exact:true}).waitFor({timeout:10000})
    // The first rule: its order is 0, which the backend reads as "last".
    await drop.first().click()
    const note=page.getByRole('status').filter({hasText:'Suodatin ”Rule r1” poistettu'})
    await note.waitFor({timeout:3000})
    assert.equal(await page.getByRole('alertdialog').count(),0)
    assert.deepEqual(await order(),['r2:true','r3:true'])
    await note.getByRole('button',{name:'Kumoa',exact:true}).click()
    await page.getByText('Rule r1',{exact:true}).waitFor({timeout:3000})
    assert.deepEqual(await order(),['r1:false','r2:true','r3:true'],'same place, still off')
    assert.equal(await note.count(),0)
    // A rule that could not be deleted stays, with no Undo offered.
    await page.evaluate(()=>{window.failDelete=true})
    await drop.nth(1).click();await page.waitForTimeout(200)
    assert.deepEqual(await order(),['r1:false','r2:true','r3:true'])
    assert.equal(await page.getByText('Rule r2',{exact:true}).count(),1)
    assert.equal(await page.getByRole('button',{name:'Kumoa',exact:true}).count(),0)
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
