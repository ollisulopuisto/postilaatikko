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
    const dots=page.locator('[data-unread-dot]'),unread=await dots.count();assert.ok(unread>0,'the rows have unread dots')
    await rows.nth(0).getByRole('checkbox').focus();await page.keyboard.press('Space');assert.equal(await page.locator('.quick-row-action').count(),0)
    // The checkbox has the dot's place, so the dot stands before the date (owner
    // 2026-12-31), on ticked and other rows. On the blue of a ticked row its
    // usual blue would not show.
    assert.equal(await dots.count(),unread,'unread mail still has its dot while selecting')
    for(const theme of ['dark','light']){
      await page.evaluate(theme=>{document.documentElement.classList.toggle('dark',theme==='dark');document.documentElement.dataset.theme=theme},theme);await page.waitForTimeout(400)
      for(const dot of await rows.evaluateAll(all=>all.map(row=>{
        const dot=row.querySelector('[data-unread-dot]'),d=dot.getBoundingClientRect(),box=row.querySelector('[role=checkbox]').getBoundingClientRect(),c=document.createElement('canvas').getContext('2d',{willReadFrequently:true})
        const paint=colors=>{for(const color of colors){c.fillStyle=color;c.fillRect(0,0,1,1)}return [...c.getImageData(0,0,1,1).data].slice(0,3).map(v=>(v/=255)<=.04045?v/12.92:((v+.055)/1.055)**2.4).reduce((sum,v,i)=>sum+v*[.2126,.7152,.0722][i],0)}
        const under=[];for(let el=row;el;el=el.parentElement)under.unshift(getComputedStyle(el).backgroundColor)
        const [hi,lo]=[paint(under),paint([getComputedStyle(dot).backgroundColor])].sort((a,b)=>b-a)
        return {apart:d.left>box.right||d.right<box.left,ticked:row.dataset.bulkChecked==='true',shown:d.width>=8&&Number(getComputedStyle(dot).opacity)===1,contrast:(hi+.05)/(lo+.05)}
      })))assert.ok(dot.apart&&dot.shown&&(!dot.ticked||dot.contrast>=3),`${theme}: ${JSON.stringify(dot)}`)
    }
    await page.evaluate(()=>{document.documentElement.classList.add('dark');document.documentElement.dataset.theme='dark'})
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
        if(name==='GetConversations')return [0,1,2].map(i=>({threadId:'sample'+i,accountId:'a',folderId:args[1],subject:'Synthetic row '+i,snippet:'Mail fixture',messageCount:1,unreadCount:i===0?1:0,participants:[{name:'Example sender',email:'sender@example.test'}],latestDate:'2026-11-20T12:00:00Z',messageIds:['sample-message'+i]}))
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
    // Only the end of an unread mail's subject gives way to its dot.
    await rows.nth(0).click();await page.locator('[data-conversation-row][data-open="true"]').waitFor()
    const places=()=>page.evaluate(()=>[...document.querySelectorAll('[data-conversation-row]')].map(row=>{
      const at=el=>{const r=el.getBoundingClientRect();return [r.left,r.top,r.right].map(Math.round).join(' ')}
      return [...row.querySelectorAll('.truncate')].map(el=>at(el).split(' ').slice(0,2).join(' ')).concat(at(row.querySelector('.items-baseline > span:last-child')),at(row.querySelector('.items-baseline').parentElement.previousElementSibling))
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
    // The ticked rows have the only colour. The row pointed at is only grey, so it
    // cannot pass for a ticked one, and the other rows look as they did before.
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
    assert.deepEqual(look.map(row=>[row.dim,row.grey]),[[100,false],[100,false],[100,false]],'mail that is not ticked is not dimmed')
    // The small text stays readable on the stronger colour, in both themes.
    for(const theme of ['light','dark']){
      await page.evaluate(theme=>{document.documentElement.className=theme;document.documentElement.dataset.theme=theme},theme);await settle()
      const contrast=await page.evaluate(()=>{
        const c=document.createElement('canvas').getContext('2d',{willReadFrequently:true})
        const lum=colours=>{for(const colour of colours){c.fillStyle=colour;c.fillRect(0,0,1,1)};const [r,g,b]=[...c.getImageData(0,0,1,1).data].map(v=>{v/=255;return v<=.03928?v/12.92:((v+.055)/1.055)**2.4});return .2126*r+.7152*g+.0722*b}
        const row=document.querySelector('[data-bulk-checked="true"]'),under=[];for(let el=row;el;el=el.parentElement)under.unshift(getComputedStyle(el).backgroundColor)
        const back=lum(under);return Math.min(...[...document.querySelectorAll('[data-bulk-checked="true"] .truncate, [data-bulk-checked="true"] .truncate + span')].map(el=>{const text=lum([...under,getComputedStyle(el).color]);return (Math.max(text,back)+.05)/(Math.min(text,back)+.05)}))
      })
      assert.ok(contrast>=4.5,`${theme}: contrast ${contrast.toFixed(1)} in a ticked row`)
      // In a ticked row too, the sender of unread mail stands out more than that of read mail.
      const senders=await page.evaluate(()=>['0','2'].map(n=>{
        const c=document.createElement('canvas').getContext('2d',{willReadFrequently:true})
        c.fillStyle=getComputedStyle(document.querySelectorAll('[data-conversation-row]')[n].querySelector('span.truncate')).color;c.fillRect(0,0,1,1);return c.getImageData(0,0,1,1).data[3]
      }))
      assert.ok(senders[0]>senders[1],`${theme}: unread ${senders[0]}, read ${senders[1]}`)
    }
    await page.emulateMedia({contrast:'more'});await settle();await outline(1,'clear');await page.emulateMedia({contrast:null})
    await page.waitForFunction(()=>[...document.querySelectorAll('.quick-selection-checkbox')].every(el=>el.getBoundingClientRect().width>=23.5))
    await page.screenshot({path:join(captures,'o6-real-message-list.png'),fullPage:true})
    // Ticked neighbours are one block: one outline, and no line, corner or gap
    // of another colour where they meet. A mail that is not ticked splits it.
    const seams=async()=>{
      await page.mouse.move(630,890);await settle()
      const shot=(await page.screenshot()).toString('base64')
      return page.evaluate(async shot=>{
        const image=new Image();image.src=`data:image/png;base64,${shot}`;await image.decode()
        const c=document.createElement('canvas');c.width=image.width;c.height=image.height
        const probe=c.getContext('2d',{willReadFrequently:true});probe.drawImage(image,0,0)
        const rows=[...document.querySelectorAll('[data-conversation-row]')].map(row=>row.getBoundingClientRect())
        return rows.slice(1).map((row,i)=>{
          const top=Math.floor(rows[i].bottom)-6,height=Math.ceil(row.top)+6-top,colours=new Set()
          for(const x of [row.left+3,row.left+row.width/2,row.right-4])for(let y=0;y<height;y++)colours.add(probe.getImageData(Math.round(x),top+y,1,1).data.join())
          return colours.size
        })
      },shot)
    }
    const tops=()=>rows.evaluateAll(items=>items.map(row=>row.querySelector('.truncate').getBoundingClientRect().top))
    const apart=await tops();assert.ok((await seams()).every(n=>n>1),'a mail that is not ticked stays apart')
    await rows.nth(1).getByRole('checkbox').click();await page.evaluate(()=>document.activeElement.blur())
    assert.deepEqual(await seams(),[1,1],'one colour from the first ticked mail to the last')
    assert.equal(await page.locator('.selection-run').count(),1,'one outline')
    assert.deepEqual(await tops(),apart,'the text stays where it was')
    await page.screenshot({path:join(captures,'o6-one-block.png'),fullPage:true})
    await page.getByRole('toolbar').getByRole('button',{name:'Close',exact:true}).click()
    assert.equal(await page.locator('.quick-row-action').count(),9)
    await settle();assert.deepEqual((await looks()).map(row=>row.dim),[100,100,100],'nothing is dim without a selection')
    assert.deepEqual(errors,[])
  }finally{await browser.close();await server.close()}
})
