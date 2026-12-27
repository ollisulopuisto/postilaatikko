import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captures=process.env.POSTI_FEEDBACK_SCREENSHOT_DIR || '/tmp/posti-feedback-captures'
const luminance=css=>{const n=css.match(/[\d.]+/g).slice(0,3).map(Number),c=(css.startsWith('color(')?n:n.map(v=>v/255)).map(v=>v<=0.04045?v/12.92:((v+0.055)/1.055)**2.4);return .2126*c[0]+.7152*c[1]+.0722*c[2]}
const contrast=(a,b)=>{const [hi,lo]=[luminance(a),luminance(b)].sort((x,y)=>y-x);return (hi+.05)/(lo+.05)}
test('mail acted on says on its own row what was done, however quick the answer',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'actionFeedback'),plugins:[{name:'needs-me-mount',resolveId(id){if(id==='/needs-me-mount.js')return id},load(id){if(id==='/needs-me-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5342,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:640,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/needs-me-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5342/needs-me-fixture')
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
    // Counts the time a strip was on the screen, and what it said.
    const watch=()=>page.evaluate(()=>{const from=performance.now();window.seen={};const look=()=>{
      for(const el of document.querySelectorAll('[data-row-stamp]')){
        const row=el.closest('[data-conversation-row]'),box=el.getBoundingClientRect()
        if(box.height<40||Number(getComputedStyle(row).opacity)<.9)continue
        const key=row.querySelector('[role=checkbox]').ariaLabel.at(-1),at=performance.now();const s=window.seen[key]??={from:at,said:el.innerText.trim(),kind:el.dataset.rowStamp};s.ms=Math.round(at-s.from)
      }
      if(performance.now()-from<1800)requestAnimationFrame(look);else window.watched=true};window.watched=false;look()})
    const seen=async()=>{await page.waitForFunction(()=>window.watched);return page.evaluate(()=>window.seen)}
    const check=(got,want)=>{
      assert.deepEqual(Object.fromEntries(Object.entries(got).map(([key,s])=>[key,`${s.kind}: ${s.said}`])),want)
      for(const [key,s] of Object.entries(got))assert.ok(s.ms>=500,`row ${key} was marked for only ${s.ms} ms`)
    }
    await rows.nth(1).hover();await watch();await rows.nth(1).getByRole('button',{name:'Delete',exact:true}).click({force:true,timeout:4000})
    check(await seen(),{1:'trash: Moved to trash'});assert.equal(await rows.count(),5,'and the row is gone')
    await rows.nth(1).hover();await watch();await rows.nth(1).getByRole('button',{name:'Done',exact:true}).last().click({force:true,timeout:4000})
    check(await seen(),{2:'archive: Archived'});assert.equal(await rows.count(),4)
    // Several at once, as the buttons over a selection do it.
    await page.mouse.move(630,890);await watch()
    await page.evaluate(async()=>{
      const {messageAnimations}=await import('/src/lib/stores/messageAnimations.svelte.ts'),ids=['sample-message3','sample-message4']
      messageAnimations.startRemoval(ids,'move');await new Promise(done=>setTimeout(done,10));for(const id of ids)window.gone.add(id)
      for(const fn of window.events['messages:moved']??[])fn({messageIds:ids});messageAnimations.settleRemoval(ids)
    })
    await page.waitForTimeout(90);await page.evaluate(()=>document.getAnimations().forEach(a=>a.pause()));await page.screenshot({path:join(captures,'several.png')});await page.evaluate(()=>document.getAnimations().forEach(a=>a.play()))
    check(await seen(),{3:'move: Moved',4:'move: Moved'});assert.equal(await rows.count(),2)
    // Put to sleep: the row leaves. Marked for later: it says so and stays.
    assert.deepEqual(await rows.evaluateAll(all=>all.map(row=>JSON.parse(row.dataset.mailRowKey)[1])),['sample0','sample5'])
    await watch();await page.evaluate(async()=>{window.gone.add('sample-message5');const {announceSnoozed}=await import('/src/lib/stores/snoozeDialog.svelte.ts');window.asleep=announceSnoozed([{accountId:'a',conversationId:'sample5'}])})
    check(await seen(),{5:'snooze: Snoozed'});assert.equal(await rows.count(),1)
    assert.deepEqual(await page.evaluate(()=>window.asleep),['sample-message5'],'an undo knows the mail')
    // A mark on mail that stays is its own feedback: there at once, while the server still thinks.
    const mark=async(name,act,sign)=>{
      const there=()=>rows.first().locator(sign).count()
      assert.equal(await there(),0,name)
      await page.evaluate(()=>{window.wait=500});await page.evaluate(act,true);await page.waitForTimeout(60)
      assert.equal(await there(),1,`${name}: at once`);assert.equal(await page.locator('[data-row-stamp]').count(),0,'without covering the mail')
      await page.waitForTimeout(900);assert.equal(await there(),1,`${name}: stays`)
      await page.evaluate(act,false);await page.waitForTimeout(350);assert.equal(await there(),0,`${name}: gone before the answer`)
      await page.waitForTimeout(600);assert.equal(await there(),0,name)
      await page.evaluate(()=>{window.refuse=true});await page.evaluate(act,true);await page.waitForTimeout(60);assert.equal(await there(),1)
      await page.waitForTimeout(900);assert.equal(await there(),0,`${name}: taken back when the server says no`)
      await page.evaluate(()=>{window.refuse=false;window.wait=10})
    }
    // In the list of everything, as in the Later list the mail itself would leave.
    await page.getByRole('button',{name:'All',exact:true}).first().click();await page.waitForTimeout(400)
    await mark('star',on=>{void import('/src/lib/stores/stars.svelte.ts').then(m=>m.stars.set(['sample-message0'],on)).catch(()=>{})},'[role=img][aria-label="Starred"]')
    await mark('later',on=>{void import('/src/lib/stores/later.svelte.ts').then(m=>m.laterQueue.setWithUndo('a','sample0',on)).catch(()=>{})},'[data-later-mark]')
    // The mark leaps up large before it takes its place, and stays there.
    const sizes=await page.evaluate(async()=>{
      const {stars}=await import('/src/lib/stores/stars.svelte.ts');void stars.set(['sample-message0'],true);const seen=[],from=performance.now()
      while(performance.now()-from<900){await new Promise(requestAnimationFrame);const mark=document.querySelector('[role=img][aria-label="Starred"]');if(mark)seen.push(mark.getBoundingClientRect().width)}
      return {largest:Math.max(...seen),end:seen.at(-1)}
    })
    assert.ok(sizes.largest>2.5*sizes.end&&sizes.end>8,JSON.stringify(sizes))
    // Taken off in the Later list, the mail leaves that list and says why.
    await page.evaluate(()=>{window.later=[{accountId:'a',conversationId:'sample0'}]});await page.getByRole('button',{name:/^(Later|Needs me)/}).first().click();await page.waitForTimeout(400)
    await watch();await page.evaluate(async()=>{window.gone.add('sample-message0');const {laterQueue}=await import('/src/lib/stores/later.svelte.ts');await laterQueue.setWithUndo('a','sample0',false)})
    check(await seen(),{0:'unlater: Removed from Later'});assert.equal(await rows.count(),0)
    // What cannot be undone says so more strongly and for longer, once it is confirmed.
    await page.evaluate(()=>window.gone.clear());await page.getByRole('button',{name:'Projects fixture'}).click();await rows.nth(5).waitFor()
    await page.evaluate(()=>window.list.requestDelete(['sample-message2'],true));const dialog=page.getByRole('alertdialog').or(page.getByRole('dialog'));await dialog.waitFor()
    assert.equal(await page.locator('[data-row-stamp]').count(),0,'nothing is said before it is confirmed')
    await watch();await dialog.getByRole('button',{name:/delete/i}).click()
    await page.waitForTimeout(450);const look=await page.locator('[data-row-stamp]').evaluate(el=>{const s=getComputedStyle(el);return {text:s.color,fill:s.backgroundColor}});await page.screenshot({path:join(captures,'final.png')})
    const final=await seen();check(final,{2:'destroy: Permanently deleted'});assert.ok(final[2].ms>=850,`${final[2].ms} ms to read it`)
    assert.ok(contrast(look.text,look.fill)>=4.5,JSON.stringify(look))
    // Not less without movement: the strip is not an animation.
    await page.emulateMedia({reducedMotion:'reduce'});await rows.nth(0).hover();await watch();await rows.nth(0).getByRole('button',{name:'Delete',exact:true}).click({force:true,timeout:4000})
    check(await seen(),{0:'trash: Moved to trash'})
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
