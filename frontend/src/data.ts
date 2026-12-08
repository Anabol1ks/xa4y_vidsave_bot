export const platformNames = ["TikTok","Instagram","YouTube"] as const
export type Platform = typeof platformNames[number]
export type Period = "24h" | "7d" | "30d" | "all"
export const periods:Record<Period,string> = {"24h":"24 часа","7d":"7 дней","30d":"30 дней",all:"Всё время"}
const base = [280,315,270,380,360,400,455]
const labels = ["03 дек","04 дек","05 дек","06 дек","07 дек","08 дек","09 дек"]
const failures = [8,7,9,10,9,11,14]
export function series(period:Period,platform:Platform|"all"="all",chat:"all"|"private"|"group"="all"){
 const allocate=(count:number)=>{const a=Math.round(count*.55),b=Math.round(count*.33);return [a,b,count-a-b]}
 const byPlatform=(count:number)=>platform==="all"?count:allocate(count)[platformNames.indexOf(platform)]
 const byChat=(count:number)=>chat==="all"?count:chat==="private"?Math.round(count*.72):count-Math.round(count*.72)
 let requests:number[],errors:number[],dates:string[]
 if(period==="24h"){requests=[16,12,10,8,22,34,41,53,60,69,72,58];errors=[0,1,0,0,1,1,2,1,2,2,2,2];dates=Array.from({length:12},(_,i)=>String(i*2).padStart(2,"0")+":00")}
 else if(period==="7d"){requests=base;errors=failures;dates=labels}
 else {requests=period==="30d"?[740,880,930,980,1100,1050,1240,1310,1290,1520]:[1860,2210,2580,3070,3510,3990,4550,5170,5660,6220,7100,7850];errors=requests.map(x=>Math.round(x*.028));dates=requests.map((_,i)=>period==="30d"?String(10+i*3>30?10+i*3-30:10+i*3).padStart(2,"0")+(10+i*3>30?" дек":" ноя"):["Янв","Фев","Мар","Апр","Май","Июн","Июл","Авг","Сен","Окт","Ноя","Дек"][i])}
 return requests.map((r,i)=>{const n=byChat(byPlatform(r)),e=Math.min(n,byChat(byPlatform(errors[i])));return {date:dates[i],requests:n,success:n-e,errors:e}})
}
export function totals(s:ReturnType<typeof series>){return s.reduce((a,x)=>({requests:a.requests+x.requests,success:a.success+x.success,errors:a.errors+x.errors}),{requests:0,success:0,errors:0})}
export const userCounts:Record<Period,{active:number;new:number}>={"24h":{active:86,new:12},"7d":{active:342,new:86},"30d":{active:815,new:217},all:{active:1248,new:1248}}
export const users=Array.from({length:38},(_,i)=>({id:1042-i*7,first:"0"+(1+i%8)+".12.2026",last:i===0?"2 мин назад":i<10?i*6+" мин назад":i<20?i-8+" ч назад":Math.floor(i/7)+" д назад",requests:Math.max(1,36-i),success:Math.max(1,36-i)-Number(i%4===0&&i<32),new:i%5===0,platform:platformNames[i%3]}))
export const initialSettings={maintenance:false,tiktok:true,instagram:true,youtube:true,photos:true,fallback:true,compression:true,batch:true,batchLimit:3,userLimit:10}
export type Settings=typeof initialSettings
export const format=(n:number)=>new Intl.NumberFormat("ru-RU").format(n)
export const rate=(s:number,n:number)=>n?new Intl.NumberFormat("ru-RU",{maximumFractionDigits:1,minimumFractionDigits:1}).format(s/n*100)+"%":"—"
