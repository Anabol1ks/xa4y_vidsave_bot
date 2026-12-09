import {test,expect,type Page} from "@playwright/test"

const now="2026-12-09T06:00:00Z",start="2026-12-02T06:00:00Z"
const counts={requests:2460,success:2392,failed:68}
const settings={version:1,maintenance:false,tiktok:true,instagram:true,youtube:true,photos:true,fallback:true,compression:true,batch:true,batch_limit:3,user_limit:10}
const user={id:1042,first_seen_at:start,last_seen_at:now,requests:24,success:23}
const cache={id:812,platform:"tiktok",hit_count:8,created_at:start,last_used_at:now}
const distribution={samples:23,p50_ms:1200,p95_ms:4200}
function analytics(period="7d",platform="all"){
 const n=period==="24h"?{requests:30,success:29,failed:1}:platform==="tiktok"?{requests:1353,success:1320,failed:33}:counts
 return {period,generated_at:now,start,tracking_since:"2026-11-01T00:00:00Z",counts:n,previous:{requests:2000,success:1900,failed:100},success_rate:n.success/n.requests*100,timeline:Array.from({length:period==="24h"?6:7},(_,i)=>{const length=period==="24h"?6:7;const split=(v:number)=>Math.floor(v/length)+(i<v%length?1:0);const success=split(n.success),failed=split(n.failed);return {start:new Date(Date.parse(start)+i*86400000).toISOString(),requests:success+failed,success,failed}}),platforms:[{key:"tiktok",...n}],delivery:[{key:"fresh",requests:n.success,success:n.success,failed:0}],errors:[{status:"busy",count:n.failed}],latency:distribution}
}
async function fixture(page:Page,opts:{outside?:boolean;denied?:boolean;cookieMissing?:boolean}={}){
 let state={...settings},removed=false,events:unknown[]=[],expired=false,failAnalytics=false,conflict=false
 const calls:{path:string;method:string;body:unknown;query:URLSearchParams}[]=[]
 await page.route("https://telegram.org/js/telegram-web-app.js*",r=>r.fulfill({contentType:"application/javascript",body:opts.outside?"":`window.Telegram={WebApp:{initData:"signed-test-fixture",colorScheme:"dark",ready(){},expand(){},close(){},onEvent(){},offEvent(){},setHeaderColor(){},setBackgroundColor(){},BackButton:{show(){},hide(){},onClick(){},offClick(){}}}}`}))
 await page.route("**/api/admin/v1/**",async r=>{
  const u=new URL(r.request().url()),path=u.pathname.replace("/api/admin/v1",""),method=r.request().method(),body=r.request().postDataJSON() as Record<string,unknown>|null
  calls.push({path,method,body,query:u.searchParams})
  const reply=(data:unknown,status=200)=>r.fulfill({status,contentType:"application/json",body:JSON.stringify(data)})
  const view=()=>({desired:state,effective:state,deployment_ceilings:{...settings,fallback:false},smart_queue_locked:true,instagram_posts_locked:true})
  if(path==="/auth/telegram")return opts.denied?reply({error:"owner_required"},403):reply({authenticated:true,expires_at:now})
  if(path==="/auth/session")return opts.cookieMissing?reply({error:"authentication_required"},401):reply({authenticated:true,expires_at:now})
  if(expired)return reply({error:"authentication_required"},401)
  const period=u.searchParams.get("period")??"7d"
  if(path==="/overview")return reply({analytics:analytics(period),users_since_tracking:1248,active_users:342,new_users:86,dau:86,wau:342,mau:815,historical_cached_links:8421})
  if(path==="/analytics")return failAnalytics?reply({error:"temporarily_unavailable"},503):reply(analytics(period,u.searchParams.get("platform")??"all"))
  if(path==="/users")return reply({items:u.searchParams.get("search")==="999999"?[]:u.searchParams.get("cursor")?[{...user,id:1035}]:[user],next_cursor:u.searchParams.get("cursor")?null:1042,counts_scope:"since_tracking"})
  if(path==="/bot")return reply({generated_at:now,started_at:start,revision:"a3a06f6",ready:true,queue:{enabled:true,workers:3,running:1,pending:0,pending_limit:6,admitted:1,joined_total:18,rejected_total:4,timed_out_total:0},runtime_since_start:{extractors:[{name:"yt-dlp",platform:"tiktok",attempts:20,success:19,failure:1,last_success:now,last_failure:start}],queue_wait_recent:distribution,fallback_attempts:10,fallback_success:9,fallback_failure:1,fallback_skipped:0,cache_send_failures:2,stale_video_ids:0,compression_active:0,compression_attempts:13,compression_success:12,compression_failure:1,compression_input_bytes:100,compression_output_bytes:36,compression_time_recent:distribution},successful_latency_24h:[],errors_24h:[],video_cache_rows:8421,photo_cache_rows:214,instagram_post_cache_rows:0,effective_settings:state})
  if(path==="/deployments")return reply({items:[{id:1,revision:"a3a06f6",started_at:start}],next_cursor:null,kind:"runtime_start"})
  if(path==="/settings"&&method==="GET")return reply(view())
  if(path==="/settings"&&method==="PATCH"){
   if(conflict){conflict=false;return reply({error:"settings_version_conflict"},409)}
   if(body?.expected_version!==state.version)return reply({error:"settings_version_conflict"},409)
   const {expected_version,confirm,...patch}=body;const before=state;state={...state,...patch,version:state.version+1}
   events.unshift({id:events.length+1,action:"settings_changed",before,after:state,created_at:now})
   return reply(view())
  }
  if(path==="/cache")return reply({items:removed?[]:[cache],next_cursor:null,kind:"video"})
  if(path==="/cache/invalidate"){removed=true;return reply({removed:true,id:812})}
  if(path==="/audit")return reply({items:events,next_cursor:null})
  if(path==="/auth/logout")return reply({authenticated:false})
  return reply({error:"not_found"},404)
 })
 return {calls,expire:()=>expired=true,fail:()=>failAnalytics=true,recover:()=>failAnalytics=false,conflict:()=>conflict=true}
}
test("outside Telegram fails closed without API requests",async({page})=>{
 const f=await fixture(page,{outside:true});await page.goto("/")
 await expect(page.getByText("Открой в Telegram")).toBeVisible();expect(f.calls).toEqual([])
})
test("owner denial and cookie transport failure",async({page})=>{
 await fixture(page,{denied:true});await page.goto("/");await expect(page.getByText("Доступ закрыт")).toBeVisible()
})
test("no dashboard when session cookie is unavailable",async({page})=>{
 await fixture(page,{cookieMissing:true});await page.goto("/");await expect(page.getByText("Сессия завершена")).toBeVisible()
})
test("native exchange, live overview, Radix filter and expiry",async({page})=>{
 const f=await fixture(page);await page.goto("/")
 await expect(page.getByRole("heading",{name:"Обзор",exact:true})).toBeVisible()
 await expect(page.locator(".hero-number")).toHaveText(/2\s392/)
 expect(f.calls[0].body).toEqual({init_data:"signed-test-fixture"})
 expect(f.calls[1].path).toBe("/auth/session")
 await page.getByRole("combobox",{name:"Период",exact:true}).click()
 await page.getByRole("option",{name:"24 часа"}).click()
 await expect(page.locator(".hero-number")).toHaveText("29")
 await page.getByRole("button",{name:/^TikTok/}).click()
 await expect(page.getByRole("heading",{name:"Аналитика",exact:true})).toBeVisible()
 await expect(page.getByRole("combobox",{name:"Платформа",exact:true})).toHaveText("TikTok")
 await page.getByRole("button",{name:"Ошибки",exact:true}).click()
 await expect(page.getByRole("group",{name:"График: Ошибки"})).toBeVisible()
 expect(f.calls.some(c=>c.path==="/analytics"&&c.query.get("platform")==="tiktok"&&c.query.get("period")==="24h")).toBeTruthy()
 f.expire();await page.getByRole("button",{name:"Обновить данные"}).click();await expect(page.getByText("Сессия завершена")).toBeVisible()
})
test("API error recovery and pseudonymous cursor pagination",async({page})=>{
 const f=await fixture(page);f.fail();await page.goto("/#analytics")
 await expect(page.getByText("Не удалось загрузить")).toBeVisible();f.recover()
 await page.getByRole("button",{name:"Повторить"}).click()
 await expect(page.getByRole("group",{name:"График: Запросы"})).toBeVisible()
 await page.getByRole("navigation",{name:"Мобильная навигация"}).getByRole("button",{name:"Люди",exact:true}).click()
 await page.getByRole("button",{name:/Пользователь #1042/}).click()
 await expect(page.getByRole("dialog",{name:"Пользователь #1042"})).toBeVisible()
 await page.getByRole("button",{name:"Закрыть",exact:true}).click()
 await page.getByLabel("Поиск пользователя").fill("999999");await expect(page.getByText("Ничего не найдено")).toBeVisible()
 await page.getByRole("button",{name:"Сбросить фильтры"}).click()
 await page.getByRole("button",{name:"Следующая страница"}).click()
 await expect(page.getByText("Пользователь #1035")).toBeVisible()
 expect(f.calls.some(c=>c.path==="/users"&&c.query.get("cursor")==="1042")).toBeTruthy()
})
test("settings use server version, confirmations, conflict and cache invalidation",async({page})=>{
 const f=await fixture(page);await page.goto("/#management")
 const maintenance=page.getByRole("switch",{name:"Технические работы"})
 await maintenance.click();await page.getByRole("button",{name:"Отмена"}).click()
 await expect(maintenance).not.toBeChecked()
 expect(f.calls.filter(c=>c.method==="PATCH")).toHaveLength(0)
 f.conflict();await maintenance.click();await page.getByRole("button",{name:"Подтвердить"}).click()
 await expect(page.getByText(/Настройки изменились/)).toBeVisible();await expect(maintenance).not.toBeChecked()
 await maintenance.click();await page.getByRole("button",{name:"Подтвердить"}).click()
 await expect(maintenance).toBeChecked()
 expect(f.calls.filter(c=>c.method==="PATCH").at(-1)?.body).toEqual({expected_version:1,maintenance:true,confirm:true})
 await expect(page.getByText("Изменены настройки",{exact:true})).toBeVisible()
 await expect(page.getByRole("switch",{name:"Instagram-карусели"})).toBeDisabled()
 await expect(page.getByRole("switch",{name:"Резервный загрузчик"})).toBeDisabled()
 await page.getByRole("button",{name:"Удалить запись 812"}).click()
 await page.getByRole("button",{name:"Подтвердить"}).click()
 await expect(page.getByText("Запись кэша удалена")).toBeVisible()
 expect(f.calls.find(c=>c.path==="/cache/invalidate")?.body).toEqual({id:812,confirm:true})
})
test("five authenticated pages, two themes, responsive widths",async({page})=>{
 test.setTimeout(120000);await fixture(page);await page.goto("/")
 for(const width of [320,360,390,430,1280]){
  await page.setViewportSize({width,height:844})
  for(const [tab,label] of [["overview","Обзор"],["analytics","Аналитика"],["people","Люди"],["bot","Бот"],["management","Управление"]]){
   await page.goto("/#"+tab);await expect(page.getByRole("heading",{name:label,exact:true})).toBeVisible()
   await expect(page.locator("main .console, main .overview")).toBeVisible()
   for(const theme of ["dark","light"]){
    if(await page.locator("html").getAttribute("data-theme")!==theme)await page.getByRole("button",{name:theme==="dark"?"Тёмная тема":"Светлая тема"}).click()
    await expect(page.locator("html")).toHaveAttribute("data-theme",theme)
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBeTruthy()
    if(width===390||width===1280)await page.screenshot({path:"test-results/screenshots/"+tab+"-"+width+"-"+theme+".png",fullPage:true,animations:"disabled"})
   }
  }
 }
})
