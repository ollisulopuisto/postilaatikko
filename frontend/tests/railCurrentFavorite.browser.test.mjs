// Mounts the rail with synthetic favorites; never touches a mailbox.
import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captures=process.env.POSTI_RAIL_CAPTURES
test('the rail highlights the favorite the list shows; a virtual favorite can be edited from its menu',{skip:!browserModule,timeout:90000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));if(captures)mkdirSync(captures,{recursive:true})
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'railCurrent'),plugins:[{name:'rail-mount',resolveId(id){if(id==='/rail-mount.js')return id},load(id){if(id==='/rail-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5245,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  let browser
  try{
    await server.listen();const{chromium}=await import(browserModule);browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
    const page=await browser.newPage({viewport:{width:120,height:560}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/rail-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture" style="display:flex;height:560px"></div></body></html>'}));await page.goto('http://127.0.0.1:5245/rail-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css');await import('/src/lib/iconify-offline.ts')
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(t,k)=>t[k]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:()=>async()=>[]})}}
      await(await import('/src/lib/i18n/index.ts')).initI18n('fi')
      const{navigationCards}=await import('/src/lib/stores/navigationCards.svelte.ts')
      navigationCards.sync([
        {id:'virtual:v1',kind:'virtual',name:'Outi Uusi',folderId:'v1'},
        {id:'virtual:v2',kind:'virtual',name:'Lukematon Peliteoria',folderId:'v2'},
        {id:'folder:a:f',kind:'folder',name:'Laskut',accountId:'a',folderId:'f',path:'Laskut'},
      ])
      for(const id of ['virtual:v1','virtual:v2','folder:a:f'])navigationCards.addQuick(id)
      window.edited=[]
      const{mount}=await import('/rail-mount.js');const Rail=(await import('/src/lib/components/rail/ExtensionRail.svelte')).default
      mount(Rail,{target:document.querySelector('#fixture'),props:{currentAccountId:'virtual',currentFolderId:'v2',onEditVirtualFolder:id=>window.edited.push(id)}})
    })
    const pressed=()=>page.locator('[data-quick-id]').evaluateAll(nodes=>nodes.filter(n=>n.getAttribute('aria-pressed')==='true').map(n=>n.dataset.quickId))
    await page.locator('[data-quick-id]').first().waitFor()
    if(captures)await page.screenshot({path:`${captures}/rail.png`})
    assert.deepEqual(await pressed(),['virtual:v2'],'only the favorite the list shows is highlighted')
    // Owner 2026-12-18: one highlight only; Mail yields to the current favorite.
    assert.deepEqual(await page.locator('nav [aria-pressed="true"]').count(),1,'only one rail item is highlighted')
    await page.locator('[data-quick-id="virtual:v2"]').click({button:'right'})
    await page.getByRole('menuitem',{name:'Muokkaa virtuaalikansiota'}).click()
    assert.deepEqual(await page.evaluate(()=>window.edited),['v2'])
    await page.locator('[data-quick-id="folder:a:f"]').click({button:'right'})
    assert.equal(await page.getByRole('menuitem',{name:'Muokkaa virtuaalikansiota'}).count(),0,'a plain folder has no virtual-folder editor')
    assert.deepEqual(errors,[])
  }finally{await browser?.close();await server.close()}
})
