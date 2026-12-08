import {test,expect} from "@playwright/test"
test("approved Pulse overview and analytics filters",async({page})=>{
 await page.goto("/")
 await expect(page.getByRole("heading",{name:"Обзор",exact:true})).toBeVisible()
 await expect(page.getByText("2 392",{exact:true})).toBeVisible()
 await page.getByLabel("Период",{exact:true}).selectOption("24h")
 await expect(page.getByText("2 392",{exact:true})).toHaveCount(0)
 await page.getByRole("button",{name:/^TikTok/}).click()
 await expect(page.getByRole("heading",{name:"Аналитика",exact:true})).toBeVisible()
 await expect(page.getByLabel("Платформа",{exact:true})).toHaveValue("TikTok")
 await page.getByRole("button",{name:"Ошибки",exact:true}).click()
 await expect(page.getByRole("group",{name:"График: Ошибки"})).toBeVisible()
})
test("people search, detail and empty state",async({page})=>{
 await page.goto("/#people")
 await page.getByLabel("Поиск пользователя").fill("1042")
 await page.getByRole("button",{name:/Пользователь #1042/}).click()
 await expect(page.getByRole("dialog",{name:"Карточка пользователя"})).toBeVisible()
 await page.getByRole("button",{name:"Закрыть",exact:true}).click()
 await page.getByLabel("Поиск пользователя").fill("999999")
 await expect(page.getByText("Ничего не найдено")).toBeVisible()
 await page.getByRole("button",{name:"Сбросить фильтры"}).click()
 await page.getByRole("button",{name:"Следующая страница"}).click()
 await expect(page.getByText("9–16 из 38")).toBeVisible()
})
test("settings require confirmation and remain synthetic",async({page})=>{
 const requests:string[]=[]
 page.on("request",r=>{if(r.url().includes("/api/"))requests.push(r.url())})
 await page.goto("/#management")
 const maintenance=page.getByRole("switch",{name:"Технические работы"})
 await maintenance.click()
 await expect(page.getByRole("alertdialog")).toBeVisible()
 await page.getByRole("button",{name:"Отмена"}).click()
 await expect(maintenance).not.toBeChecked()
 await maintenance.click()
 await page.getByRole("button",{name:"Подтвердить"}).click()
 await expect(maintenance).toBeChecked()
 await expect(page.getByText("Технические работы: включено")).toBeVisible()
 await page.getByRole("button",{name:"Удалить",exact:true}).click()
 await page.getByRole("button",{name:"Подтвердить"}).click()
 await expect(page.getByRole("button",{name:"Удалить",exact:true})).toBeDisabled()
 await expect(page.getByRole("switch",{name:"Instagram-карусели"})).toBeDisabled()
 await page.getByRole("navigation",{name:"Мобильная навигация"}).getByRole("button",{name:"Бот",exact:true}).click()
 await expect(page.getByText("Технические работы",{exact:true})).toBeVisible()
 expect(requests).toEqual([])
})
test("both themes and five pages fit mobile and desktop",async({page})=>{
 test.setTimeout(120000)
 for(const width of [320,360,390,430,1280]){
  await page.setViewportSize({width,height:844})
  for(const tab of ["overview","analytics","people","bot","management"]){
   await page.goto("/#"+tab)
   for(const theme of ["dark","light"]){
    const active=await page.locator("html").getAttribute("data-theme")
    if(active!==theme)await page.getByRole("button",{name:theme==="dark"?"Тёмная тема":"Светлая тема"}).click()
    await expect(page.locator("html")).toHaveAttribute("data-theme",theme)
    await expect(page.locator("h1")).toBeVisible()
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth)).toBeTruthy()
    if(width===390||width===1280){
     await page.screenshot({path:"test-results/screenshots/"+tab+"-"+width+"-"+theme+".png",fullPage:true,animations:"disabled"})
    }
   }
  }
 }
})
