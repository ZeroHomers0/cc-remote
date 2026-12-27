<script setup lang="ts">
import {computed,ref,shallowRef} from 'vue'
type App={ID:string,Label:string,Count:number}
const apps=ref<App[]>([]), selected=ref(localStorage.getItem('cc-app')||'codex')
const active=computed(()=>apps.value.find(a=>a.ID===selected.value))
type Card={Status?:string,Action?:string,Hint?:string,ID:string,Label:string,Plan:string,Current:boolean,Five:number,Week:number,FiveReset:string,WeekReset:string}
const cards=ref<Card[]>([]), busy=ref(false), error=ref(''), message=ref(''), paired=ref(false), updated=ref('')
const current=computed(()=>cards.value.find(c=>c.Current))
const best=computed(()=>cards.value[0])
const sorted=computed(()=>[...cards.value].sort((a,b)=>Number(b.Current)-Number(a.Current)))
const dialog=ref<HTMLDialogElement>(), target=ref<Card>()
const needPair=ref(false),deviceCode=ref('')
const rows=[
 {key:'Five',reset:'FiveReset',label:'5 \u5c0f\u65f6'},
 {key:'Week',reset:'WeekReset',label:'\u6bcf\u5468'}
] as const
import {request,PairRequired} from './relay'
async function run(action:string,key?:string){
 if(busy.value)return
 busy.value=true;error.value='';message.value=''
 try{
  if(action==='logout'){await request('logout');paired.value=false;needPair.value=true;cards.value=[];apps.value=[];return}
  if(key)await request('pair',{},key)
  const change=action==='switch'
  const result=change?await request('switch',{App:selected.value,Action:target.value?.Action,ID:target.value?.ID,From:current.value?.ID}):await request('cards',{App:selected.value})
  apps.value=result.Apps??[{ID:'codex',Label:'Codex',Count:result.Cards?.length||0}]
  selected.value=result.App||'codex'
  localStorage.setItem('cc-app',selected.value)
  cards.value=result.Cards||[]
  if(result.Error)throw Error(result.Error)
  if(!result.Apps)throw Error('请更新电脑端 CC Remote 后再切换供应商')
  deviceCode.value=result.DeviceCode;paired.value=true;needPair.value=false
  updated.value=new Date().toLocaleTimeString('zh-CN',{hour12:false})
  if(change)message.value=active.value?.Label+' 已更新。现有会话可能需要重启客户端。'
 }catch(e){if(e instanceof PairRequired){needPair.value=true;paired.value=false;cards.value=[];apps.value=[]};error.value=e instanceof TypeError?'无法连接，请检查电脑和网络状态':String((e as Error).message);if(action==='switch')cards.value=[]}
 finally{busy.value=false}
}
type InstallEvent=Event & {prompt():Promise<unknown>}
const installPrompt=shallowRef<InstallEvent>()
const standalone=matchMedia('(display-mode: standalone)')
const installed=ref(standalone.matches)
const panel=ref<'switch'|'more'|'logout'|'install'>('more')
const canRecommend=computed(()=>best.value?.Action==='切换' && !best.value.Hint && !best.value.Current && Math.min(best.value.Five,best.value.Week)>Math.max(0,Math.min(current.value?.Five??0,current.value?.Week??0)))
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
 case '开启路由':return 'CC Switch 将改写 '+name+' 的连接配置，请求会经过本机代理再转发给所选供应商。请保持 CC Switch 运行。'
 case '路由到此':return name+' 的后续请求将通过本机代理转发给这个供应商。'
 case '回到直连并使用':return name+' 将退出路由并恢复直连，请先结束当前任务。'
 default:return '将更改电脑上的 '+name+' 配置，请先等当前任务完成。'
 }
})
function resetText(s:string){
  return s.replace(/(\D)0(\d)/g,'$1$2').replace(/d/g,'天').replace(/h/g,'小时').replace(/m/g,'分').replace(/s/g,'秒')
}
function selectApp(app:App,event:Event){
 if(busy.value||selected.value===app.ID)return
 ;(event.currentTarget as HTMLElement).scrollIntoView({inline:'nearest',block:'nearest'})
 selected.value=app.ID;cards.value=[];updated.value='';target.value=undefined
 run('read')
}
function load(){
 const key=new URLSearchParams(location.hash.slice(1)).get('pair')
 if(key)history.replaceState(null,'','/')
 run('read',key||undefined)
}
window.addEventListener('hashchange',load)
load()
</script>
<template>
<main>
  <header>
    <img src="/icon192.png" alt="" width="30" height="30">
    <b>CC Remote</b>
    <button class="icon push" :disabled="busy" @click="run('read')" aria-label="刷新额度">
      <svg :class="{spin:busy}" viewBox="0 0 24 24"><path d="M20 10a8 8 0 1 0-.9 6M20 4v6h-6"/></svg>
    </button>
    <button class="icon" aria-label="更多操作" @click="show('more')">
      <svg viewBox="0 0 24 24"><path d="M5 12h.1M12 12h.1M19 12h.1" stroke-width="3.2"/></svg>
    </button>
  </header>
  <nav v-if="apps.length>1" aria-label="应用">
    <button v-for="app in apps" :key="app.ID" :aria-pressed="selected===app.ID" :disabled="busy" @click="selectApp(app,$event)">
      {{app.Label}}<span>{{app.Count}}</span>
    </button>
  </nav>
  <div class="title">
    <h1>{{apps.length===1?active?.Label+" 供应商":"供应商"}}</h1>
    <small class="push" aria-live="polite">{{busy?'正在同步…':error?'同步失败':updated?updated+' 更新':''}}</small>
  </div>
  <p class="alert" role="alert" v-if="error&&!needPair">{{error}}</p>
  <p role="status" v-if="message">{{message}}</p>
  <section v-if="needPair&&!busy">
    <strong>连接这台手机</strong>
    <p>{{error||'请在电脑上生成配对二维码'}}，用手机扫码后选择在 Edge 中打开。</p>
  </section>
  <p v-if="!busy&&paired&&!apps.length&&!error">暂无供应商。请在 CC Switch 中启用应用并配置供应商。</p>
  <div class="loading" v-if="busy&&!cards.length" aria-label="加载中"><div></div><div></div></div>
  <section v-for="c in sorted" :key="c.ID" :class="{current:c.Current}">
    <div class="line">
      <div class="identity">
      <strong>{{c.Label.split(' · ')[0]}}</strong>
      <span class="alias" v-if="c.Label.includes(' · ')">{{c.Label.split(' · ')[1]}}</span>
      <span v-if="c.Plan" class="plan">{{c.Plan}}</span>
      <small v-if="c.Hint&&c.Action!=='开启路由'" class="hint">{{c.Hint}}</small>
      </div>
      <span v-if="c.Current" class="selected push"><i></i>{{c.Status||'使用中'}}</span>
      <button v-else-if="c.Action" class="switch push" :class="{route:c.Action.includes('路由')}" :disabled="busy" @click="show('switch',c)">{{c.Action}}</button>
    </div>
    <div v-if="c.Five>=0||c.Week>=0" class="meters">
      <div v-for="row in rows" :key="row.key" class="meter" :class="{low:c[row.key]>=0&&c[row.key]<20,empty:c[row.key]===0}">
        <div class="line"><span>{{row.label}}剩余</span><b class="push">{{c[row.key]<0?'—':c[row.key]+'%'}}</b></div>
        <div class="track"><div :style="{width:Math.max(c[row.key],0)+'%'}"></div></div>
        <small>{{resetText(c[row.reset])||(c[row.key]===100?'额度已满':c[row.key]<0?'额度未知':'重置时间未知')}}</small>
      </div>
    </div>
  </section>
  <button v-if="cards.length>2&&canRecommend" class="wide" :disabled="busy" @click="show('switch',best)">切换到最高额度 · {{best.Label.split(' · ')[0]}}</button>
  <button v-if="!installed&&paired" class="install" @click="install">
    <svg viewBox="0 0 24 24"><path d="M12 3v12m-5-5 5 5 5-5M4 16v4h16v-4"/></svg>
    安装到主屏幕
  </button>
  <dialog ref="dialog" aria-labelledby="heading" @click.self="dialog?.close()">
    <div class="content">
      <div class="line">
        <strong id="heading">{{({switch:target?.Action+' · '+target?.Label+'？',logout:'解除本机配对？',more:'更多操作',install:'安装到主屏幕'})[panel]}}</strong>
        <button class="icon push" aria-label="关闭" @click="dialog?.close()"><svg viewBox="0 0 24 24"><path d="m6 6 12 12M6 18 18 6"/></svg></button>
      </div>
      <template v-if="panel==='more'">
        <p v-if="paired">本机编号 · {{deviceCode}}</p>
        <p>额度来自 CC Switch。当前供应商置顶，其余账号按两个周期中较低的剩余比例排序。</p>
        <button v-if="canRecommend" class="wide" :disabled="busy" @click="show('switch',best)">切换到最高额度 · {{best.Label.split(' · ')[0]}}</button>
        <button v-if="paired" class="wide danger" :disabled="busy" @click="show('logout')">解除本机配对</button>
      </template>
      <template v-else-if="panel==='install'">
        <p>在安卓 Edge 中打开本页，点底部菜单 ☰，选择「添加到手机」或「添加到主屏幕」，再按提示确认。</p>
        <p>如只提供快捷方式，也可将它固定到桌面。请使用已配对的浏览器。</p>
      </template>
      <template v-else>
        <p>{{panel==='switch'?confirmation:'下次连接需要重新扫码。'}}</p>
        <div class="actions"><button @click="dialog?.close()">取消</button><button class="primary" :disabled="busy" @click="dialog?.close();run(panel)">{{panel==='switch'?'确认'+target?.Action:'解除配对'}}</button></div>
      </template>
    </div>
  </dialog>
</main>
</template>
<style src="./style.css"></style>
