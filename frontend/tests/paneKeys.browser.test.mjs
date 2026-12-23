import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
// Selkeä: F6 moves to the next pane and Shift+F6 to the previous one, from
// anywhere: the list, a search field and inside a message's own frame.
test('F6 and Shift+F6 move between the folders, the list and the message',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'paneKeys'),server:{host:'127.0.0.1',port:5417,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error',plugins:[{name:'pane-tab',resolveId:id=>id==='/pane-mount.js'?id:null,load:id=>id==='/pane-mount.js'?"export { mount } from 'svelte'":null}]})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.addInitScript(()=>{
      if(window!==window.top)return // not in a message's sandboxed frame
      localStorage.setItem('postilaatikko:context-pane-auto-hide','false')
      window.listeners=new Map();window.states=[];window.backendCalls=[]
      window.runtime=new Proxy({}, {get:(_,key)=>key==='EventsOnMultiple'?(name,callback)=>{const list=window.listeners.get(name)||[];list.push(callback);window.listeners.set(name,list);return()=>window.listeners.set(name,list.filter(cb=>cb!==callback))}:key==='EventsEmit'?(name,state)=>{if(name==='native-menu:state')window.states.push(state)}:()=>Promise.resolve()})
      window.data={};const data=window.data;Object.assign(data,{GetAppInfo:{version:'2026.11.22.1'},GetLastSeenWhatsNewVersion:'2026.11.22.1',GetComposeMode:{accountId:'demo',mode:'new'},GetWindowDecorationStatus:{effective_mode:'native'},DraftHistoryTree:{nodes:[],draftKey:'fixture',headNodeId:''},IsReady:true,GetThemeMode:'dark',GetLanguage:'fi',GetAccounts:[{id:'demo',name:'Demo',email:'demo@example.test',type:'imap',enabled:true}],GetUIState:{selectedAccountId:'unified',selectedFolderId:'inbox',selectedFolderName:'Inbox',selectedFolderType:'inbox'},GetUnifiedFolderCount:1,GetUnifiedFolderConversations:[{threadId:'thread1',accountId:'demo',folderId:'inbox',subject:'Fixture subject',snippet:'Fixture snippet',latestDate:new Date().toISOString(),messageCount:1,unreadCount:0,participants:[{name:'Fixture sender',email:'fixture@example.test'}],messageIds:['m1']}]})
      const backend=new Proxy({}, {get:(_,key)=>(...args)=>{window.backendCalls.push([key,args]);return Promise.resolve(key==='GetConversation'?{threadId:'thread1',subject:'Fixture subject',messages:[{id:'m1',accountId:'demo',folderId:'inbox',threadId:'thread1',subject:'Fixture subject',fromName:'Fixture sender',fromEmail:'fixture@example.test',toList:'[]',ccList:'[]',date:new Date().toISOString(),bodyHtml:'<p>Fixture body <a href="https://example.test/">fixture link</a></p>',bodyText:'Fixture body',isRead:true,bodyFetched:true}]}:key==='ResolveMailActionTarget'?args[0].messages.map(message=>message.messageId):key in data?data[key]:key.startsWith('Get')||key.startsWith('List')?[]:null)}})
      window.go={app:{App:backend,ComposerApp:backend,ReaderApp:{GetConfig:async()=>null,Call:(operation,args)=>backend[operation](...args)}}}
    })
    await page.goto('http://127.0.0.1:5417',{waitUntil:'domcontentloaded'})
    await page.locator('[data-mail-row-key]').first().waitFor({timeout:30000})
    const pane=()=>page.evaluate(()=>JSON.parse(document.querySelector('[data-native-context]').dataset.nativeContext)[5])
    const press=async(key,want,why)=>{await page.keyboard.press(key);await page.waitForFunction(want=>JSON.parse(document.querySelector('[data-native-context]').dataset.nativeContext)[5]===want,want,{timeout:2000}).catch(()=>{});assert.equal(await pane(),want,why)}
    assert.equal(await pane(),'messageList')
    await press('F6','viewer','list to message')
    await press('F6','sidebar','message round to folders')
    await press('F6','messageList','folders to list')
    await press('Shift+F6','sidebar','back to folders')
    await press('Shift+F6','viewer','round to message')
    await press('Shift+F6','messageList','back to list')
    // A message's frame sends its keys to the app.
    await page.locator('[data-mail-row-key]').first().click()
    const link=page.frameLocator('iframe').first().getByText('fixture link')
    await link.waitFor({timeout:15000})
    for(const [key,want] of [['F6','sidebar'],['Shift+F6','messageList']]){
      await page.locator('iframe').first().contentFrame().locator('p').first().click({position:{x:3,y:3}})
      await page.waitForFunction(()=>JSON.parse(document.querySelector('[data-native-context]').dataset.nativeContext)[5]==='viewer')
      await link.focus()
      assert.equal(await page.evaluate(()=>document.activeElement?.tagName),'IFRAME')
      await press(key,want,`${key} from a link in the message`)
      assert.notEqual(await page.evaluate(()=>document.activeElement?.tagName),'IFRAME')
    }
    // From a text field the keyboard leaves the field too.
    await page.keyboard.press('/')
    await page.waitForFunction(()=>document.activeElement?.tagName==='INPUT',null,{timeout:5000})
    await press('F6','viewer','search field to message')
    assert.notEqual(await page.evaluate(()=>document.activeElement?.tagName),'INPUT')
    // Other modifiers are not ours.
    await press('Control+F6','viewer','Ctrl+F6 stays with the system')
    // An open menu keeps its keys.
    await page.evaluate(()=>{const m=document.createElement('div');m.setAttribute('role','menu');m.id='probe-menu';document.body.append(m)})
    await press('F6','viewer','no move behind an open menu')
    await page.evaluate(()=>document.getElementById('probe-menu').remove())
    // A mail tab has the list and the message only.
    await page.route('**/pane-fixture',route=>route.fulfill({contentType:'text/html',body:'<div id="fixture" style="height:100vh"></div>'}))
    await page.goto('http://127.0.0.1:5417/pane-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css')
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {mount}=await import('/pane-mount.js')
      const {default:Window}=await import('/src/MailWindowApp.svelte')
      mount(Window,{target:document.querySelector('#fixture'),props:{config:{accountId:'demo',folderId:'inbox',folderName:'Inbox',folderType:'inbox'}}})
    })
    await page.locator('.mail-window').waitFor({timeout:15000})
    const tabPane=()=>page.evaluate(()=>JSON.parse(document.querySelector('.mail-window').dataset.nativeContext)[3])
    const tabPress=async(key,want)=>{await page.keyboard.press(key);await page.waitForTimeout(100);assert.equal(await tabPane(),want,`${key} in a mail tab`)}
    assert.equal(await tabPane(),'messageList')
    await tabPress('F6','viewer');await tabPress('F6','messageList');await tabPress('Shift+F6','viewer');await tabPress('Shift+F6','messageList')
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
