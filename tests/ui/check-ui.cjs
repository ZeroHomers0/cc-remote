const {chromium}=require('playwright-core'),fs=require('fs'),assert=require('assert')
;(async()=>{
 const browser=await chromium.launch({channel:'msedge',headless:true})
 try{
 const page=await browser.newPage({viewport:{width:512,height:512},isMobile:true,hasTouch:true})
 const {spawn,execFileSync}=require("node:child_process")
 const key=require("node:crypto").randomBytes(32).toString("hex")
 const mf=await require("wrangler").unstable_dev("worker/index.mjs",{ip:"127.0.0.1",port:0,vars:{RELAY_SECRET:key},logLevel:'error',experimental:{disableExperimentalWarning:true}})
 let proc
 try{
 const origin='http://127.0.0.1:'+mf.port
 assert(origin.startsWith('http://127.0.0.1:'))
 const host=origin.replace('http:','ws:')+'/api/host'
 const bin=require('node:path').join(process.env.TEMP,'cc-test-host-'+process.pid+'.exe')
 execFileSync('go',['test','-c','-o',bin,'./tests/desktop'])
 proc=spawn(bin,['-test.run=TestLocalHost','-test.v'],{env:{...process.env,CC_TEST_SOCKET:host,CC_TEST_KEY:key}})
 proc.on('exit',()=>fs.rmSync(bin,{force:true}))
 const token=await new Promise((resolve,reject)=>{
 proc.stdout.on('data',b=>{const t=b.toString().match(/INVITE ([-_a-zA-Z0-9.]+)/);if(t)resolve(t[1]);else if(!b.toString().includes('INVITE'))console.log(b.toString())})
 proc.on('exit',()=>reject(Error('host stopped')))
 })
 let switches=0
 page.on('pageerror',err=>console.error(err.message))
 page.on('response',res=>{if(res.url().endsWith('/api/rpc')){switches++;console.log('rpc',res.status())}})
 await page.goto(origin+'/#pair='+token)
 await page.waitForSelector('.meter',{timeout:8000})
 // A second browser only has the public URL, even after the owner has paired.
 assert.equal(new URL(page.url()).hash,'')
 const visitor=await browser.newContext()
 try{
   const guest=await visitor.newPage()
   await guest.goto(origin+'/')
   await guest.getByText('连接这台手机',{exact:true}).waitFor({timeout:8000})
   assert.equal(await guest.locator('.meter,.switch,.meters').count(),0)
   const denied=await visitor.request.post(origin+'/api/rpc',{headers:{Origin:origin},data:{}})
   assert.equal(denied.status(),401)
   const replay=guest.waitForResponse(r=>r.url().endsWith('/api/rpc'),{timeout:8000}).then(r=>r.status())
   await guest.evaluate(t=>location.hash='pair='+t,token)
   assert.equal(await replay,401)
 }finally{await visitor.close()}
 const modes=page.locator('.modes')
 const activeMode=()=>modes.locator('button:has(.mode)').innerText()
 assert.match(await activeMode(),/直连/)
 for(const [view,action] of [['路由','开始路由'],['聚合','切换到聚合模式'],['直连','回到直连并使用']]){
  const previous=await activeMode()
  await modes.getByText(view,{exact:true}).click()
  const btn=page.getByRole('button',{name:action,exact:true})
  await btn.waitFor({timeout:5000})
  assert.equal(await activeMode(),previous)
  await btn.click()
  await page.getByText('取消',{exact:true}).click()
  assert.equal(await activeMode(),previous)
  await btn.click()
  await page.locator('dialog .primary').click()
  await page.waitForSelector('section.current')
  assert((await activeMode()).includes(view))
 }
 await page.locator('header button').first().click()
 await page.locator('header button').first().evaluate(el=>el.blur())
 await page.waitForSelector('progress.activity',{state:'detached'})

 switches=0
 for(const [w,colorScheme] of [[375,'dark'],[320,'light'],[430,'light']]){
 await page.setViewportSize({width:w,height:640})
 await page.emulateMedia({colorScheme})
 assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth && document.querySelector('.install').getBoundingClientRect().bottom<=innerHeight))
 await page.screenshot({path:process.env.TEMP+'/cc-test-'+w+'.png'})
 }
 await page.getByRole('button',{name:/Claude Code/}).click()
 await page.getByText('DeepSeek',{exact:true}).waitFor()
 assert.equal(await page.locator('.mode').count(),0)
 assert.equal(await page.locator('.meter').count(),4)
 assert.deepEqual(await page.locator('.tracks progress').evaluateAll(els=>els.map(e=>e.value)),[92,100,65,80,0])
 assert.equal(await page.locator('progress.warn:not(.exhausted)').count(),1)
 assert.equal(await page.locator('progress.exhausted').count(),1)
 assert.equal(await page.locator('progress[aria-label="每月剩余"]').count(),1)
 for(const width of [320,375,430]){
  await page.setViewportSize({width,height:710})
  assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
  if(width===375)await page.screenshot({path:process.env.TEMP+'/cc-quotas.png'})
 }
 assert.equal(await page.locator('.meter .low').innerText(),'92%')
 assert.equal(await page.getByText('协议不同',{exact:true}).count(),1)
 assert.deepEqual(await page.locator('.meter b').allTextContents(),['92%','100%','65%','80%'])
 assert.equal(await page.locator('.warning').innerText(),'每月已用完')
 assert.deepEqual(await page.locator('.split span').allTextContents(),['每周剩余 65%','每月剩余 80%'])
 assert(await page.evaluate(()=>document.body.scrollWidth<=innerWidth))
 switches=0
 await page.getByRole('button',{name:'开启路由'}).click()
 assert.match(await page.locator('dialog').innerText(),/本机代理/)
 await page.getByText('取消',{exact:true}).click()
 assert.equal(switches,0)
 for(const [choice,result] of [['仍然直连切换','使用中'],['开始路由并使用它','路由中']]){
  await page.getByRole('button',{name:'开启路由'}).click()
  await page.getByRole('button',{name:choice,exact:true}).click()
  await page.locator('section.current').filter({hasText:'OpenCode Go'}).waitFor({timeout:5000})
  assert.equal(await page.locator('.selected').innerText(),result)
  assert.equal(await page.locator('.mode').innerText(),result==='路由中'?'路由':'直连')
  await page.locator('header button').first().click()
  await page.getByRole('button',{name:'开启路由'}).waitFor({timeout:5000})
 }
 await page.getByRole('button',{name:/Codex/}).click()
 await page.waitForSelector('.meter')
 switches=0
 await page.locator('.switch').click()
 await page.getByText('取消',{exact:true}).click()
 assert.equal(switches,0)
 await page.locator('.switch').click()
 await page.getByText('确认切换',{exact:true}).click()
 await page.waitForSelector('[role=status]')
 assert.match(await page.locator('[role=status]').innerText(),/重启智能体会话/)
 assert.equal(switches,1)
 await page.locator('.install').click()
 await page.waitForSelector('dialog[open]')
 await page.locator('[aria-label=关闭]').click()
 await page.evaluate(()=>{const e=new Event('beforeinstallprompt');e.prompt=async()=>{window.prompted=true};dispatchEvent(e)})
 await page.locator('.install').click()
 assert(await page.evaluate(()=>window.prompted))
 await page.evaluate(()=>dispatchEvent(new Event('appinstalled')))
 assert.equal(await page.locator('.install').count(),0)
 await page.locator('[aria-label="\u66f4\u591a\u64cd\u4f5c"]').click()
 await page.locator('.danger').click()
 await page.locator('.primary').click()
 await page.waitForSelector('.meter',{state:'detached',timeout:6000})
 console.log('Edge checks passed')
 }finally{proc?.kill();await mf.stop()}
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
