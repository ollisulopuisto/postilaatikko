import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH

// With the mail on another computer nothing counts a view on the mail server.
// The row used to say "counting" for good there; now it is not shown.
test('the online count is shown only where something counts',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({cacheDir:fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/onlineCount`,import.meta.url)),root,plugins:[{name:'online-count-fixture',resolveId(id){if(id==='/online-count-mount.js')return id},load(id){if(id==='/online-count-mount.js')return `export {mount,unmount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5463,strictPort:true},logLevel:'error'})
  await server.listen()
  const {chromium}=await import(browserModule)
  const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:(process.env.CHROME_BIN||'/usr/bin/google-chrome-stable'),headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage()
    await page.route('**/online-count-fixture',r=>r.fulfill({contentType:'text/html',body:'<html><body><div id="fixture"></div></body></html>'}))
    await page.goto('http://127.0.0.1:5463/online-count-fixture')
    const show=async state=>page.evaluate(async state=>{
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(target,key)=>target[key]||(()=>Promise.resolve())})
      window.go={app:{App:{StartVirtualFolderOnlineCount:()=>Promise.resolve(),CancelVirtualFolderOnlineCount:()=>Promise.resolve(),GetVirtualFolderOnlineCount:id=>Promise.resolve({sessionId:id,virtualFolderId:'v',issues:[],...state})}}}
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {mount,unmount}=await import('/online-count-mount.js')
      if(window.shown)await unmount(window.shown)
      const {default:Component}=await import('/src/lib/components/list/OnlineViewCount.svelte')
      window.shown=mount(Component,{target:document.querySelector('#fixture'),props:{folderId:'v',revision:0}})
    },state)
    await show({complete:true,total:12,unread:3})
    await page.locator('[role=status]',{hasText:'12'}).waitFor()
    await show({unavailable:true})
    await page.locator('[role=status]').waitFor({state:'detached'})
    assert.equal((await page.locator('#fixture').innerText()).trim(),'')
  }finally{
    await browser.close()
    await server.close()
  }
})
