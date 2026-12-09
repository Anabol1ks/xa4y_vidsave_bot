// shadcn/ui-style Select built on Radix primitives (MIT).
import * as Select from "@radix-ui/react-select"
import {Check,ChevronDown,ChevronUp} from "lucide-react"
export function SelectField({label,value,onChange,options,disabled=false}:{label:string;value:string;onChange:(v:string)=>void;options:{value:string;label:string}[];disabled?:boolean}){
 return <Select.Root value={value} onValueChange={onChange} disabled={disabled}>
  <Select.Trigger className="select-trigger" aria-label={label}><Select.Value/><Select.Icon asChild><ChevronDown size={15}/></Select.Icon></Select.Trigger>
  <Select.Portal><Select.Content className="select-content" position="popper" sideOffset={5} collisionPadding={12}>
   <Select.ScrollUpButton className="select-scroll"><ChevronUp size={15}/></Select.ScrollUpButton>
   <Select.Viewport>{options.map(o=><Select.Item key={o.value} value={o.value} className="select-item"><Select.ItemText>{o.label}</Select.ItemText><Select.ItemIndicator><Check size={15}/></Select.ItemIndicator></Select.Item>)}</Select.Viewport>
   <Select.ScrollDownButton className="select-scroll"><ChevronDown size={15}/></Select.ScrollDownButton>
  </Select.Content></Select.Portal>
 </Select.Root>
}
