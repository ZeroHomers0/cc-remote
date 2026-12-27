const {chromium}=require('playwright-core')
;(async()=>{
 const browser=await chromium.launch({channel:'msedge',headless:true})
 try{
 const page=await browser.newPage()
 for(const [name,n,pad] of [['icon192',192,0],['icon512',512,0],['maskable',512,14]]){
 await page.setViewportSize({width:n,height:n})
 await page.setContent(`<meta name="viewport" content="width=device-width"><style>body{margin:0}</style><svg viewBox="0 0 100 100" width="${n}" height="${n}"><rect width="100" height="100" rx="${pad?0:23}" fill="#f97316"/><g transform="translate(${pad} ${pad}) scale(${1-pad/50})" fill="none" stroke="white" stroke-width="9" stroke-linecap="round" stroke-linejoin="round"><path d="M21 36H78L64 22M79 64H22L36 78"/></g></svg>`)
 await page.screenshot({path:'web/public/'+name+'.png',omitBackground:true})
 }
 }finally{await browser.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
