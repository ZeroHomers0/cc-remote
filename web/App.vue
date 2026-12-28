<script setup lang="ts">
import {computed,nextTick,ref,shallowRef} from 'vue'
type App={ID:string,Label:string,Count:number}
const apps=ref<App[]>([]), selected=ref(localStorage.getItem('cc-app')||'codex')
const active=computed(()=>apps.value.find(a=>a.ID===selected.value))
import {type Card,quotaLines,emailSuffix} from './cards'
import {request as relayRequest,PairRequired,slot,computerSlot,pairedComputers,validComputer} from './relay'
const computers=ref(pairedComputers())
const lastComputer=localStorage.getItem('cc-last-computer')||''
const computer=ref(computers.value.some(c=>c.id===lastComputer)?lastComputer:computers.value[0]?.id||'')
const computerName=computed(()=>computers.value.find(c=>c.id===computer.value)?.name||'电脑')
function request(op:string,args?:Parameters<typeof relayRequest>[1]){
 return relayRequest(op,args,undefined,computer.value)
}
function chooseComputer(event:Event){
 if(busy.value)return
 computer.value=(event.target as HTMLSelectElement).value
 localStorage.setItem('cc-last-computer',computer.value)
 resetDevice()
 run('read')
}
const cards=ref<Card[]>([]), busy=ref(false), error=ref(''), message=ref(''), paired=ref(false), updated=ref('')
const mode=computed(()=>cards.value.find(c=>c.Mode)?.Mode)
const view=computed(()=>cards.value.find(c=>c.View)?.View)
const modes=computed(()=>cards.value.find(c=>c.Modes?.length)?.Modes||[])
const current=computed(()=>cards.value.find(c=>c.Current))
const score=(c:Card)=>Math.min(c.Five,c.Week)
const best=computed(()=>cards.value.filter(c=>c.Action==='切换'&&!c.Hint&&!c.Current&&score(c)>0&&!/用完|过期|到期|失效|每月/.test(c.Quota||'')).sort((a,b)=>score(b)-score(a))[0])
const dialog=ref<HTMLDialogElement>(), target=ref<Card>()
const needPair=ref(false),deviceCode=ref(''),expiry=ref('')
const activity=ref(''),slow=ref(false),query=ref(''),searching=ref(false)
const filterBox=ref<HTMLInputElement>()
const stale=computed(()=>!!error.value&&cards.value.length>0)
const risk=computed(()=>target.value?.Quota?.match(/[^。\n ]*(?:已用完|已过期|已失效|已到期|额度耗尽)/)?.[0])
async function toggleSearch(){
 searching.value=!searching.value
 query.value=''
 if(searching.value){await nextTick();filterBox.value?.focus()}
}
function resetDevice(){
 dialog.value?.close()
 target.value=undefined;expiry.value='';deviceCode.value='';updated.value='';message.value=''
 paired.value=false;needPair.value=true;cards.value=[];apps.value=[];query.value='';searching.value=false
}
let revision=0
window.addEventListener('storage',e=>{
 if(e.key!==null&&e.key!==slot&&!e.key.startsWith(slot+':')&&!e.key.startsWith('cc-name:'))return
 computers.value=pairedComputers()
 if(e.key!==computerSlot(computer.value)&&e.key!==null)return
 revision++;resetDevice();error.value=''
 if(localStorage.getItem(computerSlot(computer.value))&&!busy.value)run('read')
})
const displayCards=computed(()=>cards.value.filter(c=>!query.value.trim()||[c.Label,c.Plan,c.Hint,...(c.Badges||[])].join(" ").toLowerCase().includes(query.value.trim().toLowerCase())).map(c=>({...c,lines:quotaLines(c),email:emailSuffix(c.Label)})))
async function run(action:string,key?:string,choice?:string, destination=computer.value, name=''){
 if(busy.value)return
 activity.value=action==='view'?'读取'+choice+'…':action==='switch'?'正在切换…':action==='logout'?'正在解绑…':key?'正在配对…':'正在同步…'
 const rev=revision,chosen=target.value
 const timer=setTimeout(()=>slow.value=true,3500)
 busy.value=true;error.value='';message.value=''
 try{
  if(action==='logout'){
    await request('logout')
    computers.value=pairedComputers()
    resetDevice()
    if(computers.value.length){
      computer.value=computers.value[0].id
      localStorage.setItem('cc-last-computer',computer.value)
      revision++
    }
    return
  }
  if(key){
    await relayRequest('pair',{},key,destination,name)
    computers.value=pairedComputers()
    computer.value=destination
    localStorage.setItem('cc-last-computer',destination)
    resetDevice()
  }
  const change=action==='switch'
  const result=change?await request('switch',{App:selected.value,View:view.value,Mode:mode.value,Action:choice??target.value?.Action,ID:target.value?.ID,From:current.value?.ID}):await request('cards',{App:selected.value,View:action==='view'?choice:undefined})
  if(rev!==revision)return
  if(result.Error)throw Error(result.Error)
  apps.value=result.Apps??[{ID:'codex',Label:'Codex',Count:result.Cards?.length||0}]
  selected.value=result.App||'codex'
  localStorage.setItem('cc-app',selected.value)
  cards.value=result.Cards||[]
  if(cards.value.length<4||change){searching.value=false;query.value=''}
  if(!result.Apps)throw Error('请更新电脑端 CC Remote 后再切换供应商')
  expiry.value=result.Expires?new Date(result.Expires*1000).toLocaleDateString('zh-CN'):''
  deviceCode.value=result.DeviceCode;paired.value=true;needPair.value=false
  updated.value=new Date().toLocaleTimeString('zh-CN',{hour12:false})
  if(change){
    message.value=choice==='仍然直连切换'?'已直连切换。该供应商需要路由，当前可能无法使用。':active.value?.Label+' · '+chosen?.Label+' 已更新。'
    if(selected.value==='codex'&&chosen?.Action!=='路由到此'){
      message.value+=' 若仍提示额度不足，在 T3 Code 当前对话的命令面板中选择「重启智能体会话」，再发送「继续」。'
    }
  }
 }catch(e){
  if(rev!==revision)return
  if(e instanceof PairRequired&&!key)resetDevice()
  error.value=e instanceof DOMException&&e.name==='TimeoutError'?'请求超时，请刷新确认电脑端状态。':e instanceof TypeError?'无法连接，请检查电脑和网络状态':String((e as Error).message)
  if(key)error.value='配对未完成。'+error.value
  if(action==='switch')error.value='切换结果未确认。'+error.value
 }finally{
  clearTimeout(timer);slow.value=false;busy.value=false
  if(new URLSearchParams(location.hash.slice(1)).get('pair'))load()
  else if(rev!==revision&&localStorage.getItem(computerSlot(computer.value)))run('read')
 }
}
type InstallEvent=Event & {prompt():Promise<unknown>}
const installPrompt=shallowRef<InstallEvent>()
const standalone=matchMedia('(display-mode: standalone)')
const installed=ref(standalone.matches)
const panel=ref<'switch'|'more'|'logout'|'install'>('more')
const canRecommend=computed(()=>!stale.value&&best.value&&current.value&&score(current.value)>=0&&score(best.value)>score(current.value))
window.addEventListener('beforeinstallprompt',e=>{
  e.preventDefault()
  installPrompt.value=e as InstallEvent
})
window.addEventListener('appinstalled',()=>{installed.value=true;installPrompt.value=undefined})
standalone.addEventListener('change',e=>{installed.value=e.matches})
function show(view:typeof panel.value,c?:Card){
  panel.value=view
  target.value=c
  if(!dialog.value?.open)dialog.value?.showModal()
}
async function install(){
  const event=installPrompt.value
  if(event){
    installPrompt.value=undefined
    try{await event.prompt();return}catch{}
  }
  show('install')
}
const confirmation=computed(()=>{
 const name=active.value?.Label
 switch(target.value?.Action){
 case '开始路由':return name+' 的请求将经本机 CC Switch 转发到所选供应商。请保持 CC Switch 运行。'+(mode.value==='聚合'?'退出聚合后，聚合模型将不可用。':'')
 case '切换到聚合模式':return '将此供应商设为聚合默认。保留电脑端的聚合成员和子代理设置，暂停故障转移。部分客户端需要重启才能看到聚合模型。'
 case '开启路由':return '直连切换过去，'+name+' 会无法使用它。开始路由会改写连接配置，请求经本机代理转发，请保持 CC Switch 运行。'
 case '路由到此':return name+' 的后续请求将通过本机代理转发给这个供应商。'
 case '回到直连并使用':return name+' 将恢复直连，请求不再经过本机代理。'+(mode.value==='聚合'?'聚合模型将不可用。':'')
 default:return '将更改电脑上的 '+name+' 配置，请先等当前任务完成。'
 }
})
function selectApp(app:App,event:Event){
 if(busy.value||selected.value===app.ID)return
 ;(event.currentTarget as HTMLElement).scrollIntoView({inline:'nearest',block:'nearest'})
 query.value='';searching.value=false;selected.value=app.ID;cards.value=[];updated.value='';target.value=undefined
 run('read')
}
function load(){
 if(busy.value)return
 const params=new URLSearchParams(location.hash.slice(1))
 const key=params.get('pair')
 const destination=params.get('computer')||''
 if(key!==null)history.replaceState(null,'','/')
 if(key&&destination&&!validComputer(destination)){
  error.value='电脑编号无效，请重新扫码。'
  return
 }
 run('read',key||undefined,undefined,destination,params.get('name')||'')
}
window.addEventListener('hashchange',load)
load()
</script>
<template>
<main>
  <header>
    <progress v-if="busy" class="activity" :aria-label="activity"></progress>
    <img src="/icon192.png" alt="" width="30" height="30">
    <b>CC Remote</b>
    <button v-if="cards.length>=4" class="icon push" :aria-pressed="searching" aria-label="搜索供应商" @click="toggleSearch">
      <svg viewBox="0 0 24 24"><circle cx="10" cy="10" r="6.5"/><path d="m15 15 6 6"/></svg>
    </button>
    <button class="icon" :class="{push:cards.length<4}" :disabled="busy" @click="run('read')" aria-label="刷新额度">
      <svg :class="{spin:busy}" viewBox="0 0 24 24"><path d="M20 10a8 8 0 1 0-.9 6M20 4v6h-6"/></svg>
    </button>
    <button class="icon" :disabled="busy" aria-label="更多操作" @click="show('more')">
      <svg viewBox="0 0 24 24"><path d="M5 12h.1M12 12h.1M19 12h.1" stroke-width="3.2"/></svg>
    </button>
  </header>
  <label v-if="computers.length>1||computers.some(c=>c.id)" class="computer-picker">
    <span>电脑</span>
    <select :value="computer" :disabled="busy" @change="chooseComputer">
      <option v-for="entry in computers" :key="entry.id" :value="entry.id">{{entry.name}}</option>
    </select>
  </label>
  <nav v-if="apps.length>1" aria-label="应用">
    <button v-for="app in apps" :key="app.ID" :aria-pressed="selected===app.ID" :disabled="busy" @click="selectApp(app,$event)">
      {{app.Label}}<span>{{app.Count}}</span>
    </button>
  </nav>
  <div v-if="mode&&modes.length" class="modes" role="group" aria-label="连接模式">
    <button v-for="item in modes" :key="item" :aria-pressed="item===view" :disabled="busy" :data-mode="item" @click="item!==view&&run('view',undefined,item)">
      {{item}}<span v-if="mode===item" class="mode">生效中</span>
    </button>
  </div>
  <input v-if="searching" ref="filterBox" class="search" type="search" v-model="query" placeholder="搜索供应商、邮箱或套餐" aria-label="搜索供应商、邮箱或套餐" @keydown.esc="toggleSearch">
  <div class="title">
    <h1>{{apps.length===1?active?.Label+" 供应商":"供应商"}}</h1>
    <span v-if="mode&&!modes.length" class="mode" :data-mode="mode" :aria-label="'当前生效模式：'+mode">{{mode}}</span>
    <small class="push" aria-live="polite">{{busy?activity:needPair?'未配对':stale?updated+' 的记录':error?'同步失败':updated?updated+' 更新':''}}</small>
  </div>
  <small class="preview-note" v-if="view&&view!==mode&&!busy">当前仍为{{mode}}。{{view==='聚合'?'选择默认供应商':view==='路由'?'选择路由目标':'选择直连供应商'}}并确认后生效。</small>
  <small v-if="slow" class="preview-note" aria-live="polite">正在等待电脑端响应，请勿重复操作。</small>
  <p class="alert" role="alert" v-if="error&&!needPair">{{error}}{{stale?' 下方为上次读取结果。':''}}<button @click="run('read')" :disabled="busy">重新读取</button></p>
  <p role="status" v-if="message">{{message}}</p>
  <section v-if="needPair&&!busy">
    <strong>连接这台手机</strong>
    <p>{{error||'请在电脑上生成配对二维码'}}，用手机扫码后选择在 Edge 中打开。</p>
  </section>
  <p v-if="!busy&&paired&&!apps.length&&!error">暂无供应商。请在 CC Switch 中启用应用并配置供应商。</p>
  <div class="loading" v-if="busy&&!cards.length" aria-label="加载中"><div></div><div></div></div>
  <p v-if="query&&!displayCards.length">未找到匹配的供应商。<button class="clear" @click="query=''">清除搜索</button></p>
  <section v-for="c in displayCards" :key="c.ID" :class="{current:c.Current,stale}">
    <div class="line">
      <div class="identity">
      <strong>{{c.Label.slice(0,c.Label.length-c.email.length)}}</strong>
      <span v-if="c.Official" class="plan">官方</span>
      <span v-for="badge in c.Badges" :key="badge" class="plan">{{badge}}</span>
      <span v-if="c.Plan" class="plan">{{c.Plan}}</span>
      <small class="email" v-if="c.email">{{c.email.trim()}}</small>
      <small v-if="c.Hint" class="hint">{{c.Hint}}</small>
      </div>
      <span v-if="c.Current" class="selected push"><i></i>{{c.Status||'使用中'}}</span>
      <button v-else-if="c.Action" class="switch push" :aria-label="c.Action" :class="{route:c.Action.includes('路由')}" :disabled="busy||stale" @click="show('switch',c)">{{c.Action==='开启路由'?'切换':c.Action==='切换到聚合模式'?'设为默认':c.Action==='回到直连并使用'?'回到直连':c.Action}}</button>
    </div>
    <div v-if="c.lines.length" class="meters">
      <div v-for="(row,i) in c.lines" :key="i" class="meter" :class="{warning:row.warning}">
        <div class="split" v-if="row.merged">
          <span v-for="(bar,k) in row.bars" :key="k">{{bar.label}} <b :class="{low:bar.low,empty:bar.empty}">{{bar.value}}%</b></span>
        </div>
        <span v-else><template v-for="(part,j) in row.parts" :key="j"><b v-if="j%2" :class="{low:row.bars[(j-1)/2]?.low,empty:row.bars[(j-1)/2]?.empty}">{{part}}</b><template v-else>{{part}}</template></template></span>
        <small v-if="row.reset&&!row.merged">{{row.reset}}</small>
        <div class="tracks" v-if="row.bars.length">
          <progress v-for="(bar,k) in row.bars" :key="k" :aria-label="bar.label" :value="bar.value" max="100"
            :class="{warn:bar.low,exhausted:bar.empty}"></progress>
        </div>
        <small v-if="row.reset&&row.merged" class="combined">最早 {{row.reset}}</small>
      </div>
    </div>
  </section>
  <button v-if="!query&&cards.length>2&&canRecommend&&best" class="wide" :disabled="busy" @click="show('switch',best)">切换到更高额度 · {{best?.Label}}</button>
  <button v-if="!installed&&paired" class="install" @click="install">
    <svg viewBox="0 0 24 24"><path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/></svg>
    安装到主屏幕
  </button>
  <dialog ref="dialog" aria-labelledby="heading" @click.self="dialog?.close()">
    <div class="content">
      <div class="line">
        <strong id="heading">{{({switch:target?.Action==='开启路由'?target.Label+' 需要路由':target?.Action+' · '+target?.Label+'？',logout:'解除与'+computerName+'的配对？',more:'更多操作',install:'安装到主屏幕'})[panel]}}</strong>
        <button class="icon push" aria-label="关闭" @click="dialog?.close()"><svg viewBox="0 0 24 24"><path d="m6 6 12 12M6 18 18 6"/></svg></button>
      </div>
      <template v-if="panel==='more'">
        <p v-if="paired">本机编号 · {{deviceCode}}<br><span v-if="expiry">配对有效至 {{expiry}}</span></p>
        <p>额度来自 CC Switch。名称、顺序和用量跟随桌面卡片。</p>
        <button v-if="canRecommend&&best&&!busy" class="wide" :disabled="busy" @click="show('switch',best)">切换到更高额度 · {{best?.Label}}</button>
        <button v-if="paired" class="wide danger" :disabled="busy" @click="show('logout')">解除本机配对</button>
      </template>
      <template v-else-if="panel==='install'">
        <p>在安卓 Edge 中打开本页，点底部菜单 ☰，选择「添加到手机」或「添加到主屏幕」，再按提示确认。</p>
        <p>如只提供快捷方式，也可将它固定到桌面。请使用已配对的浏览器。</p>
      </template>
      <template v-else>
        <div v-if="panel==='switch'" class="context">{{active?.Label}}<span v-if="mode"> · 当前{{mode}}</span></div>
        <p v-if="panel==='switch'&&risk" class="danger">目标卡片显示「{{risk}}」，切换后可能无法使用。</p>
        <p>{{panel==='switch'?computerName+' · '+confirmation:'下次连接需要重新扫码。'}}</p>
        <div v-if="panel==='switch'&&target?.Action==='开启路由'" class="choices">
          <button autofocus @click="dialog?.close()">取消</button>
          <button v-if="target.CanDirect" :disabled="busy" @click="dialog?.close();run('switch',undefined,'仍然直连切换')">仍然直连切换</button>
          <button class="primary" :disabled="busy" @click="dialog?.close();run('switch')">开始路由并使用它</button>
        </div>
        <div v-else class="actions"><button @click="dialog?.close()">取消</button><button class="primary" :disabled="busy" @click="dialog?.close();run(panel)">{{panel==='switch'?'确认'+target?.Action:'解除配对'}}</button></div>
      </template>
    </div>
  </dialog>
</main>
</template>
<style src="./style.css"></style>
