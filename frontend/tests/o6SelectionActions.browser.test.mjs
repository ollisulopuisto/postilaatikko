import {test} from 'node:test'
import assert from 'node:assert/strict'
import {createServer} from 'vite'
import {fileURLToPath} from 'node:url'
import {mkdirSync,realpathSync} from 'node:fs'
import {join} from 'node:path'
const browserModule=process.env.POSTI_PLAYWRIGHT_PATH
const captures=process.env.POSTI_O6_SCREENSHOT_DIR || '/tmp/posti-o6-captures'
test('O6 removes quick controls from every row during selection, including unresolved message IDs',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-o6'),plugins:[{name:'mount-o6',resolveId(id){if(id==='/o6-mount.js')return id},load(id){if(id==='/o6-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5287,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try {
    const page=await browser.newPage({viewport:{width:760,height:700}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/o6-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark"><body style="margin:0"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5287/o6-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css');await import('/src/lib/iconify-offline.ts')
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(t,k)=>t[k]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:()=>async()=>[]})}}
      await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {mount}=await import('/o6-mount.js');mount((await import('/tests/fixtures/O6Rows.svelte')).default,{target:document.querySelector('#fixture')})
    })
    const rows=page.locator('[data-conversation-row]');await rows.first().waitFor();assert.equal(await rows.count(),4)
    await rows.nth(1).hover();assert.equal(await page.locator('.quick-row-action').count(),12)
    // Beside the checkboxes the unread dots would look like marks of selection.
    const dots=page.locator('[data-unread-dot]'),unread=await dots.count();assert.ok(unread>0,'the rows have unread dots')
    await rows.nth(0).getByRole('checkbox').focus();await page.keyboard.press('Space');assert.equal(await page.locator('.quick-row-action').count(),0)
    assert.equal(await dots.count(),0,'no unread dots while selecting')
    for(const i of [0,1,3]){await rows.nth(i).hover();assert.equal(await page.locator('.quick-row-action').count(),0)}
    await rows.nth(2).getByRole('checkbox').click();await rows.nth(1).hover();await page.screenshot({path:join(captures,'o6-gap-selected.png'),fullPage:true})
    assert.equal(await page.locator('.quick-row-action').count(),0)
    assert.equal(await page.locator('.selection-run').count(),2)
    const boxes=await rows.evaluateAll(items=>items.map(row=>row.getBoundingClientRect().toJSON()))
    const bar=await page.locator('.selection-object-bar').boundingBox()
    assert.ok(bar.y>=boxes[2].y+45 && bar.y+bar.height<=boxes[2].bottom+1,'bar stays in reserved final-row footer')
    for(const width of [390,760]){await page.setViewportSize({width,height:700});await page.screenshot({path:join(captures,`o6-selected-${width}.png`),fullPage:true})}
    await page.evaluate(()=>{const list=document.querySelector('[data-conversation-row]').parentElement;list.style.height='180px';list.parentElement.style.height='180px';list.scrollTop=100})
    await page.waitForFunction(()=>{const bar=document.querySelector('.selection-object-bar').getBoundingClientRect();const list=document.querySelector('[data-conversation-row]').parentElement.getBoundingClientRect();return bar.bottom<=list.bottom+1 && bar.top>=list.top})
    await page.evaluate(()=>{const row=document.querySelector('[data-conversation-row]');row.style.paddingTop='50px'})
    await page.waitForFunction(()=>{const outline=document.querySelector('.selection-run').getBoundingClientRect();const list=document.querySelector('[data-conversation-row]').parentElement.getBoundingClientRect();return outline.top>=list.top-1})
    const before=await page.locator('.selection-object-bar').boundingBox()
    await page.evaluate(()=>document.querySelector('[data-conversation-row]').parentElement.scrollTop=0)
    await page.waitForFunction(()=>document.querySelector('.selection-object-bar').getBoundingClientRect().bottom<=document.querySelector('[data-conversation-row]').parentElement.getBoundingClientRect().bottom+1)
    assert.ok(before.height>0)
    await page.getByRole('toolbar').getByRole('button',{name:'Archive',exact:true}).click();assert.equal(await page.evaluate(()=>window.fixtureAction),2)
    await page.getByRole('button',{name:'Clear fixture selection'}).click();assert.equal(await dots.count(),unread,'the dots are back');await rows.nth(1).hover();assert.equal(await page.locator('.quick-row-action').count(),12)
    await page.screenshot({path:join(captures,'o6-no-selection.png'),fullPage:true});assert.deepEqual(errors,[])
  } finally {await browser.close();await server.close()}
})

test('actual MessageList wires O6 checked state and object geometry',{skip:!browserModule,timeout:60000},async()=>{
  const root=fileURLToPath(new URL('..',import.meta.url));mkdirSync(captures,{recursive:true})
  const server=await createServer({root,cacheDir:join(root,'node_modules/.vite-test',String(process.pid),'o6integration'),plugins:[{name:'needs-me-mount',resolveId(id){if(id==='/needs-me-mount.js')return id},load(id){if(id==='/needs-me-mount.js')return `export {mount} from 'svelte'`}}],server:{host:'127.0.0.1',port:5288,strictPort:true,fs:{allow:[root,realpathSync(join(root,'node_modules'))]}},logLevel:'error'})
  await server.listen();const {chromium}=await import(browserModule);const browser=await chromium.launch({executablePath:process.env.POSTI_CHROMIUM_BUNDLED?undefined:'/usr/bin/google-chrome-stable',headless:true,args:['--no-sandbox']})
  try{
    const page=await browser.newPage({viewport:{width:640,height:900}});const errors=[];page.on('pageerror',e=>errors.push(e.message))
    await page.route('**/needs-me-fixture',r=>r.fulfill({contentType:'text/html',body:'<html class="dark" data-theme="dark"><body style="margin:0"><div id="fixture"></div></body></html>'}));await page.goto('http://127.0.0.1:5288/needs-me-fixture')
    await page.evaluate(async()=>{
      await import('/src/app.css');await import('/src/sidebar-polish.css');await import('/src/lib/iconify-offline.ts');window.calls=[]
      window.runtime=new Proxy({EventsOnMultiple:()=>()=>{}},{get:(t,k)=>t[k]||(()=>Promise.resolve())})
      window.go={app:{App:new Proxy({},{get:(_,name)=>async(...args)=>{
        window.calls.push({name,args})
        if(name==='GetConversations')return [0,1,2].map(i=>({threadId:'sample'+i,accountId:'a',folderId:args[1],subject:'Synthetic row '+i,snippet:'Mail fixture',messageCount:1,unreadCount:0,participants:[{name:'Example sender',email:'sender@example.test'}],latestDate:'2026-11-20T12:00:00Z',messageIds:['sample-message'+i]}))
        if(name==='GetFTSIndexStatus')return {isComplete:true,totalCount:1,indexedCount:1}
        if(name==='IsFTSIndexing')return false
        if(/Count/.test(name))return 1
        return []
      }})}}
      await(await import('/src/lib/i18n/index.ts')).initI18n('en')
      const {mount}=await import('/needs-me-mount.js');const C=(await import('/tests/fixtures/NeedsMeWorkspace.svelte')).default
      mount(C,{target:document.querySelector('#fixture')})
    })
    const rows=page.locator('[data-conversation-row]');await rows.first().waitFor();assert.equal(await rows.count(),3)
    // Selecting moves nothing: the box takes the place of the quick actions.
    await rows.nth(0).click();await page.locator('[data-conversation-row][data-open="true"]').waitFor()
    const places=()=>page.evaluate(()=>[...document.querySelectorAll('[data-conversation-row]')].map(row=>{
      const at=el=>{const r=el.getBoundingClientRect();return [r.left,r.top,r.right].map(Math.round).join(' ')}
      return [...row.querySelectorAll('.truncate, .truncate + span')].map(at).concat(at(row.querySelector('.items-baseline').parentElement.previousElementSibling))
    }))
    await page.mouse.move(630,890);await page.waitForTimeout(400);const before=await places()
    await page.screenshot({path:join(captures,'o6-before-selecting.png')})
    await rows.nth(0).getByRole('checkbox').focus();await page.keyboard.press('Space')
    await page.getByRole('toolbar',{name:'Actions for selected messages'}).waitFor()
    await page.mouse.move(630,890);await page.waitForTimeout(400);const during=await places()
    assert.deepEqual(during[0],before[0],'the text and picture of the ticked mail stay where they were')
    assert.deepEqual(during.map(row=>row.map(place=>place.split(' ').filter((_,i)=>i!==1).join())),before.map(row=>row.map(place=>place.split(' ').filter((_,i)=>i!==1).join())),'no mail moves sideways')
    const box=await rows.nth(0).getByRole('checkbox').boundingBox(),picture=Number(before[0].at(-1).split(' ')[0])
    assert.ok(box.x+box.width<=picture,`the box is beside the picture, not on it: ${box.x+box.width} > ${picture}`)
    await page.screenshot({path:join(captures,'o6-while-selecting.png')})
    const beside=await page.evaluate(()=>[document.querySelector('[data-open-marker]').getBoundingClientRect().bottom,document.querySelector('.selection-object-bar').getBoundingClientRect().top])
    assert.ok(beside[0]<=beside[1]+4,`the arrow ends where the action bar begins: ${beside}`)
    // The open mail's arrow is one shape with its row, whichever row is pointed at.
    const arrow=()=>page.evaluate(()=>({row:getComputedStyle(document.querySelector('[data-open="true"]')).backgroundColor,fade:getComputedStyle(document.querySelector('[data-open="true"]')).backgroundImage,arrow:[...document.querySelectorAll('[data-open-marker] path')].map(el=>el.getAttribute('fill'))}))
    await rows.nth(1).hover();await page.waitForTimeout(400);const seen=await arrow()
    assert.ok(seen.arrow.includes(seen.row)&&seen.fade==='none',`the arrow has the ticked row's colour: ${JSON.stringify(seen)}`)
    assert.equal(await page.locator('.quick-row-action').count(),0)
    await rows.nth(2).getByRole('checkbox').focus();await page.keyboard.press('Space')
    await page.waitForFunction(()=>document.querySelectorAll('.selection-run').length===2)
    assert.equal(await rows.nth(1).getAttribute('data-bulk-checked'),'false')
    // An empty box is faint, so the ticked ones stand out; it is clear when it is
    // pointed at, has the keyboard, or the system asks for more contrast.
    const outline=(n,want)=>page.waitForFunction(([n,want])=>{
      const box=document.querySelectorAll('[data-conversation-row] [role=checkbox]')[n],probe=document.createElement('canvas').getContext('2d')
      probe.fillStyle=getComputedStyle(box).borderTopColor;probe.fillRect(0,0,1,1)
      const alpha=probe.getImageData(0,0,1,1).data[3]/255;window.boxAlpha=alpha
      return want==='faint'?alpha>.3&&alpha<.5:alpha===1
    },[n,want],{timeout:3000}).catch(async()=>assert.fail(`box ${n} is not ${want}: opacity ${await page.evaluate(()=>window.boxAlpha)}`))
    await page.mouse.move(630,890);await outline(1,'faint');await outline(0,'clear')
    await rows.nth(1).hover();await outline(1,'clear')
    await page.mouse.move(630,890);await outline(1,'faint')
    await rows.nth(0).getByRole('checkbox').focus();await page.keyboard.press('Tab')
    await rows.nth(1).getByRole('checkbox').focus();await outline(1,'clear')
    await rows.nth(2).getByRole('checkbox').focus();await outline(1,'faint')
    // The ticked rows have the strongest colour. The row pointed at is only grey,
    // so it cannot pass for a ticked one, and the other rows are dim and grey.
    const looks=()=>page.evaluate(()=>[...document.querySelectorAll('[data-conversation-row]')].map(row=>{
      const probe=document.createElement('canvas').getContext('2d',{willReadFrequently:true})
      probe.fillStyle=getComputedStyle(row).backgroundColor;probe.fillRect(0,0,1,1)
      const [r,g,b,a]=probe.getImageData(0,0,1,1).data,text=row.querySelector('.truncate');let dim=1
      for(let el=text;el&&el!==row.parentElement;el=el.parentElement)dim*=Number(getComputedStyle(el).opacity)
      return {colour:Math.round((Math.max(r,g,b)-Math.min(r,g,b))*a/255),fill:a>0,dim:Math.round(dim*100),grey:[...row.children].some(el=>getComputedStyle(el).filter==='grayscale(1)')}
    }))
    const settle=()=>page.waitForTimeout(400)
    await rows.nth(1).hover();await settle();let look=await looks()
    assert.ok(look[0].colour>90&&look[2].colour>90,`the ticked rows are clearly coloured: ${JSON.stringify(look)}`)
    assert.ok(look[1].fill&&look[1].colour<8,`the row pointed at is grey: ${JSON.stringify(look)}`)
    assert.deepEqual(look.map(row=>row.dim),[100,100,100])
    await rows.nth(0).hover();await page.mouse.move(630,890);await settle();look=await looks()
    assert.deepEqual(look.map(row=>row.dim),[100,60,100],'a row that is not ticked is dim')
    // The small text stays readable on the stronger colour, in both themes.
    for(const theme of ['light','dark']){
      await page.evaluate(theme=>{document.documentElement.className=theme;document.documentElement.dataset.theme=theme},theme);await settle()
      const contrast=await page.evaluate(()=>{
        const c=document.createElement('canvas').getContext('2d',{willReadFrequently:true})
        const lum=colours=>{for(const colour of colours){c.fillStyle=colour;c.fillRect(0,0,1,1)};const [r,g,b]=[...c.getImageData(0,0,1,1).data].map(v=>{v/=255;return v<=.03928?v/12.92:((v+.055)/1.055)**2.4});return .2126*r+.7152*g+.0722*b}
        const row=document.querySelector('[data-bulk-checked="true"]'),under=[];for(let el=row;el;el=el.parentElement)under.unshift(getComputedStyle(el).backgroundColor)
        const back=lum(under);return Math.min(...[...row.querySelectorAll('.truncate')].map(el=>{const text=lum([...under,getComputedStyle(el).color]);return (Math.max(text,back)+.05)/(Math.min(text,back)+.05)}))
      })
      assert.ok(contrast>=4.5,`${theme}: contrast ${contrast.toFixed(1)} in a ticked row`)
    }
    assert.deepEqual(look.map(row=>row.grey),[false,true,false],'and has no colour')
    await page.emulateMedia({contrast:'more'});await settle();look=await looks();assert.equal(look[1].dim,100);assert.equal(look[1].grey,false);await outline(1,'clear');await page.emulateMedia({contrast:null})
    await page.waitForFunction(()=>[...document.querySelectorAll('.quick-selection-checkbox')].every(el=>el.getBoundingClientRect().width>=23.5))
    await page.screenshot({path:join(captures,'o6-real-message-list.png'),fullPage:true})
    await page.getByRole('toolbar').getByRole('button',{name:'Close',exact:true}).click()
    assert.equal(await page.locator('.quick-row-action').count(),9)
    await settle();assert.deepEqual((await looks()).map(row=>row.dim),[100,100,100],'nothing is dim without a selection')
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
