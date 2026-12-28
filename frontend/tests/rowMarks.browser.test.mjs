import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captures=process.env.POSTI_FEEDBACK_SCREENSHOT_DIR || '/tmp/posti-feedback-captures'

test('star and bookmark are buttons on the row: offered, answering the pointer, marking at once',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'actionFeedback'),plugins:[{name:'needs-me-mount',resolveId(id){if(id==='/needs-me-mount.js')return id},load(id){if(id==='/needs-me-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5345,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:640,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/needs-me-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5345/needs-me-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css');await import('/src/sidebar-polish.css');await import('/src/lib/iconify-offline.ts');window.calls=[];window.gone=new Set();window.wait=10
      window.events={};window.runtime=new Proxy({EventsOnMultiple:(name,fn)=>{(window.events[name]??=[]).push(fn);return()=>{}}},{get:(t,k)=>t[k]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:(_,name)=>async(...args)=>{
        window.calls.push({name,args})
        if(name==='GetConversations')return [0,1,2,3,4,5].filter(i=>!window.gone.has('sample-message'+i)).map(i=>({threadId:'sample'+i,accountId:'a',folderId:args[1],subject:'Synthetic row '+i,snippet:'Mail fixture',messageCount:1,unreadCount:0,participants:[{name:'Example sender',email:'sender@example.test'}],latestDate:'2026-11-20T12:00:00Z',messageIds:['sample-message'+i]}))
        if(name==='GetFTSIndexStatus')return {isComplete:true,totalCount:1,indexedCount:1}
        if(name==='IsFTSIndexing')return false
        if(/Count/.test(name))return 1
        if(/^(Un)?[Ss]tar$|^ChangeLaterWithUndo$/.test(name)){await new Promise(done=>setTimeout(done,window.wait));if(window.refuse)throw new Error('no');if(name==='ChangeLaterWithUndo')window.later=args[2]?[{accountId:'a',conversationId:'sample0'}]:[];return {changed:true,operationId:'later'}}
        if(name==='GetReadLaterQueue')return window.later??[]
        if(name==='ResolveMailActionTarget')return args[0].messages.map(m=>m.messageId)
        if(name==='DeletePermanently'){await new Promise(done=>setTimeout(done,window.wait));for(const id of args[0])window.gone.add(id);for(const fn of window.events['messages:deleted']??[])fn(args[0]);return}
        if(/Trash|Archive/.test(name)){
          await new Promise(done=>setTimeout(done,window.wait))
          const ids=args.flat(2).filter(id=>/^sample-message\d$/.test(id));for(const id of ids)window.gone.add(id)
          for(const fn of window.events['messages:moved']??[])fn({messageIds:ids})
          return {operationId:'op-'+ids.join('-'),movedToTrash:true,atomic:true}
        }
        return []
      }})}}
      await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {mount}=await import('/needs-me-mount.js');const C=(await import('/tests/fixtures/NeedsMeWorkspace.svelte')).default
      mount(C,{target:document.querySelector('#fixture')})
    })
    const rows=page.locator('[data-conversation-row]');await rows.first().waitFor();assert.equal(await rows.count(),6)
    await page.getByRole('button',{name:'All',exact:true}).first().click();await page.waitForTimeout(400)
    // In the row the marks are buttons: the row pointed at offers an outline, the
    // icon pointed at grows and fills, and a press marks at once.
    for(const [name,label] of [['star','Star'],['later','Mark for later']]){
      const button=rows.first().locator('.mark-button').nth(name==='star'?0:1),offer=()=>button.evaluate(el=>({shown:getComputedStyle(el.querySelector('.mark-offer')).opacity,size:el.querySelector('.mark').getBoundingClientRect().width,fill:getComputedStyle(el.querySelector('.mark-offer path')).fill}))
      assert.equal(await button.getAttribute('aria-label'),label)
      await rows.nth(2).hover();await page.waitForTimeout(250);assert.equal((await offer()).shown,'0',`${name}: nothing on a row that is not pointed at`)
      await rows.first().hover({position:{x:200,y:12}});await page.waitForTimeout(250);const row=await offer();assert.equal(row.shown,'1',`${name}: the row offers it`);assert.equal(row.fill,'none')
      await button.hover();await page.waitForTimeout(250);const icon=await offer();assert.ok(icon.size>row.size*1.2&&icon.fill!=='none',`${name}: the icon answers the pointer ${JSON.stringify([row,icon])}`)
      if(process.env.POSTI_FEEDBACK_SCREENSHOT_DIR)await page.screenshot({path:join(captures,`hover-${name}.png`)})
      await page.evaluate(()=>{window.wait=500});await button.click();await page.waitForTimeout(60);assert.equal(await rows.first().locator(`[data-mark=${name}]`).count(),1,`${name}: marked at once`)
      assert.equal(await button.getAttribute('aria-pressed'),'true');assert.equal(await button.getAttribute('aria-label'),label,'the state changes, not the name')
      await page.waitForTimeout(900);await page.mouse.move(630,890);assert.equal(await rows.first().locator(`[data-mark=${name}]`).count(),1,`${name}: stays`)
      // A web view enlarges the picture it already has, so it has to be drawn large.
      const mark=await rows.first().locator(`[data-mark=${name}]`).evaluate(el=>({drawn:el.querySelector('svg').clientWidth,seen:el.querySelector('svg').getBoundingClientRect().width,offer:el.closest('.mark').querySelector('.mark-offer svg').getBoundingClientRect().width}))
      assert.ok(mark.drawn>=16*2.8,`${name}: drawn as large as it leaps ${JSON.stringify(mark)}`);assert.ok(Math.abs(mark.seen-mark.offer)<0.1,`${name}: rests at the size of its outline ${JSON.stringify(mark)}`)
      await button.click();await page.waitForTimeout(900);assert.equal(await rows.first().locator(`[data-mark=${name}]`).count(),0,`${name}: a second press takes it off`)
    }
    // The buttons on the left take the colour of what they do.
    const fills=[];for(const n of [0,1,2]){const action=rows.first().locator('.quick-row-action').nth(n);const rest=await action.evaluate(el=>getComputedStyle(el).backgroundColor);await action.hover();await page.waitForTimeout(250);const fill=await action.evaluate(el=>getComputedStyle(el).backgroundColor);assert.notEqual(fill,rest);fills.push(fill);await page.screenshot({path:join(captures,`hover-action-${n}.png`)})}
    assert.equal(new Set(fills).size,3,`each has its own: ${fills}`)
    // While selecting, a mark stays to be seen and cannot be pressed.
    await rows.first().locator('.mark-button').first().click();await page.waitForTimeout(700)
    await rows.nth(1).getByRole('checkbox').focus();await page.keyboard.press('Space');await page.waitForTimeout(300)
    assert.equal(await rows.first().locator('[data-mark=star]').count(),1);assert.equal(await rows.first().locator('.row-marks').evaluate(el=>el.inert),true)
    assert.equal((await rows.evaluateAll(all=>all.filter(row=>[...row.querySelectorAll('.mark-offer')].some(el=>getComputedStyle(el).opacity==='1')).length)),0,'no offers while selecting')
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
