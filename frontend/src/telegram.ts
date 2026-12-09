import {api} from "./api"
type Theme="light"|"dark"
type Insets={top:number;right:number;bottom:number;left:number}
type Bridge={
 initData:string;colorScheme:Theme;ready:()=>void;expand:()=>void;close:()=>void
 onEvent?:(event:string,handler:()=>void)=>void;offEvent?:(event:string,handler:()=>void)=>void
 setHeaderColor?:(color:string)=>void;setBackgroundColor?:(color:string)=>void
 safeAreaInset?:Insets;contentSafeAreaInset?:Insets
 BackButton?:{show:()=>void;hide:()=>void;onClick:(fn:()=>void)=>void;offClick:(fn:()=>void)=>void}
}
declare global{interface Window{Telegram?:{WebApp?:Bridge}}}
export const bridge=()=>window.Telegram?.WebApp
export function applyInsets(){
 const tg=bridge()
 for(const side of ["top","right","bottom","left"] as const){
  const value=Math.max(0,tg?.safeAreaInset?.[side]??0,tg?.contentSafeAreaInset?.[side]??0)
  document.documentElement.style.setProperty("--tg-safe-"+side,Math.min(value,200)+"px")
 }
}
export function systemTheme():Theme{return bridge()?.colorScheme??(matchMedia("(prefers-color-scheme: light)").matches?"light":"dark")}
export function syncTheme(theme:Theme){
 document.documentElement.dataset.theme=theme
 document.documentElement.style.colorScheme=theme
 const color=theme==="dark"?"#101113":"#F6F7F9"
 try{bridge()?.setHeaderColor?.(color);bridge()?.setBackgroundColor?.(color)}catch{}
}
type AuthReply={authenticated:boolean;expires_at:string}
let pending:Promise<AuthReply>|undefined
// Do not send an initData value anywhere except the same-origin auth exchange.
// One in-flight exchange prevents duplicate requests under StrictMode.
export function authenticate(){
 if(pending)return pending
 const raw=bridge()?.initData
 if(!raw)return Promise.reject(new Error("telegram_required"))
 pending=(async()=>{
  await api<AuthReply>("/auth/telegram",{method:"POST",body:{init_data:raw},auth:false})
  // Prove the browser actually retained the cookie before showing private data.
  const result=await api<AuthReply>("/auth/session",{auth:false})
  if(!result.authenticated)throw new Error("session_missing")
  return result
 })()
 const current=pending
 void current.finally(()=>{if(pending===current)pending=undefined}).catch(()=>{})
 return current
}
