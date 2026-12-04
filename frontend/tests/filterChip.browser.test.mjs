import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync} from 'node:fs'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captureDir=process.env.POSTI_BROWSER_CAPTURE_DIR||'/tmp/posti-filter-chip-captures'
mkdirSync(captureDir,{recursive:true})
// #448: one view token states the active view. There is no second chip row,
// and switching views never shifts the list.
test('the view bar names the active view, extra filters sit in a menu, and grouping is one click away',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url))
  const server=await createServer({cacheDir:fileURLToPath(new URL(`../node_modules/.vite-test/${process.pid}/filterChip`,import.meta.url)),root,plugins:[{name:'filter-chip-fixture',resolveId(id){if(id==='/list-mount.js')return id},load(id){if(id==='/list-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5201,strictPort:true},logLevel:'error'})
  await server.listen()
  const {chromium}=await import(browserModule)
  const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:1280,height:900}})
    const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/filter-chip-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture"></div></body></html>'}))
    await page.goto('http://127.0.0.1:5201/filter-chip-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css')
      window.calls=[]
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(target,key)=>target[key]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:(_,name)=>(...args)=>{
        window.calls.push({name,args,at:performance.now()})
        if(name==='GetConversations')return Promise.resolve([])
        if(name==='GetFTSIndexStatus')return Promise.resolve({complete:true,totalMessages:0,indexedMessages:0})
        if(name==='IsFTSIndexing')return Promise.resolve(false)
        // Exact per-view counts come from the helper (#448).
        if(name==='GetConversationCount')return Promise.resolve(args[2]==='unread'?7:args[2]==='readLater'?3:0)
        if(/Count/.test(name))return Promise.resolve(0)
        return Promise.resolve([])
      }})}}
      await (await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {accountStore}=await import('/src/lib/stores/accounts.svelte.ts')
      accountStore.accounts=['a','b'].map(id=>({account:{id,name:`Account ${id}`,email:`${id}@example.test`,enabled:true,authType:'oauth2',imapHost:'imap.gmail.com'},folders:[],loading:false,syncing:false,error:null,lastSync:null}))
      const {mount}=await import('/list-mount.js')
      const {default:Component}=await import('/tests/fixtures/FilterChipWorkspace.svelte')
      window.component=mount(Component,{target:document.querySelector('#fixture')})
    })
    const chipRow=page.locator('span',{hasText:'Filter:'})
    const lastListFilter=()=>page.evaluate(()=>{
      const calls=window.calls.filter(c=>c.name==='GetConversations')
      return calls.length?calls[calls.length-1].args[5]:null
    })

    await page.locator('.message-list-scroll').waitFor()
    const allListTop=await page.locator('.message-list-scroll').evaluate(el=>el.getBoundingClientRect().top)

    const bar=page.locator('[data-list-view-bar]')
    const segment=name=>bar.getByRole('button',{name,exact:true})
    // The active segment's label, without its count.
    const pressed=async()=>bar.locator('button[aria-pressed="true"]').evaluate(el=>el.childNodes[0].textContent.trim())
    await bar.waitFor()
    assert.equal(await pressed(),'All')
    // Counts: Unread and Needs me show the helper's exact numbers; All shows none.
    await page.waitForFunction(()=>document.querySelector('[data-list-view-bar] [data-view-count="unread"]')?.textContent?.trim()==='7')
    assert.equal(await bar.locator('[data-view-count="readLater"]').innerText(),'3')
    assert.equal(await bar.locator('[data-view-count=""]').count(),0,'no count on All')
    assert.equal(await page.locator('.spark-list-unread').count(),0,'the title no longer repeats the unread count')

    // The bar names the active view; switching never shifts the list.
    await page.getByRole('button',{name:'Triage unread',exact:true}).click()
    await page.waitForFunction(()=>window.calls.some(c=>c.name==='GetConversations'&&c.args[5]==='unread'))
    assert.equal(await lastListFilter(),'unread','triage unread must filter the list')
    assert.equal(await pressed(),'Unread')
    assert.equal(await chipRow.count(),0,'no second filter row')
    assert.equal(await page.locator('.message-list-scroll').evaluate(el=>el.getBoundingClientRect().top),allListTop,'switching views must not shift the list')

    // Clicking a segment is the same as choosing that view.
    await segment('All').click()
    await page.waitForFunction(()=>{const c=window.calls.filter(x=>x.name==='GetConversations');return c[c.length-1].args[5]===''})
    assert.equal(await pressed(),'All')

    // Extra filters live in the filter menu and show as a chip with a clear button.
    await page.getByRole('button',{name:'More filters',exact:true}).click()
    await page.getByRole('menuitem',{name:'Starred',exact:true}).click()
    await page.waitForFunction(()=>{const c=window.calls.filter(x=>x.name==='GetConversations');return c[c.length-1].args[5]==='starred'})
    assert.equal(await page.locator('.message-list-scroll').evaluate(el=>el.getBoundingClientRect().top),allListTop,'an extra filter must not shift the list')
    await page.getByRole('button',{name:'Clear filter',exact:true}).click()
    await page.waitForFunction(()=>{const c=window.calls.filter(x=>x.name==='GetConversations');return c[c.length-1].args[5]===''})

    // Grouping is a quiet link under the bar; a click switches by day ⇄ by sender.
    const grouping=page.locator('[data-list-grouping]')
    const before=await grouping.getAttribute('aria-label')
    await grouping.click()
    await page.waitForFunction(b=>document.querySelector('[data-list-grouping]')?.getAttribute('aria-label')!==b,before)
    assert.match(await grouping.getAttribute('aria-label'),/Grouping: By (day|sender)/)

    await page.screenshot({path:`${captureDir}/filter-chip.png`})
    assert.deepEqual(errors,[],'no unhandled page errors')
  }finally{
    await browser.close()
    await server.close()
  }
})
