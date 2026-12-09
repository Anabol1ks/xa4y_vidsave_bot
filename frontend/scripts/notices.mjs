import fs from "node:fs"
import path from "node:path"
const lock=JSON.parse(fs.readFileSync("package-lock.json","utf8"))
const files=[]
const missing=[]
for(const [dir,info] of Object.entries(lock.packages)){
 if(!dir||info.dev||!fs.existsSync(dir))continue
 const pkg=JSON.parse(fs.readFileSync(path.join(dir,"package.json"),"utf8"))
 const matches=fs.readdirSync(dir).filter(name=>/^(license|licence|copying|notice|ofl)([.\-_].*)?$/i.test(name)&&fs.statSync(path.join(dir,name)).isFile())
 files.push("=== "+pkg.name+" "+pkg.version+" ("+(pkg.license??"unspecified")+") ===\n"+matches.map(name=>fs.readFileSync(path.join(dir,name),"utf8")).join("\n\n"))
 if(!matches.length)missing.push(pkg.name)
}
fs.mkdirSync("dist/licenses",{recursive:true})
fs.writeFileSync("dist/licenses/dependencies.txt",files.join("\n\n"))
console.log("Third-party notices:",files.length,"packages; no bundled license file:",missing.join(", ")||"none")
