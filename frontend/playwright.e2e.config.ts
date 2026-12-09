import {defineConfig} from "@playwright/test"

export default defineConfig({
 testDir:"./e2e",workers:1,timeout:60000,retries:0,
 use:{baseURL:process.env.XA4Y_E2E_ORIGIN,browserName:"chromium",ignoreHTTPSErrors:true,viewport:{width:390,height:844},colorScheme:"dark"},
 reporter:"list",
})
