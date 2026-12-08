// Adapted from shadcn/ui (MIT), Radix alert-dialog.
import * as AlertDialog from "@radix-ui/react-alert-dialog"
import {Button} from "./button"
export function ConfirmDialog({open,onOpenChange,title,description,onConfirm}:{open:boolean;onOpenChange:(open:boolean)=>void;title:string;description:string;onConfirm:()=>void}){
 return <AlertDialog.Root open={open} onOpenChange={onOpenChange}><AlertDialog.Portal><AlertDialog.Overlay className="dialog-overlay"/><AlertDialog.Content className="dialog-content"><AlertDialog.Title className="dialog-title">{title}</AlertDialog.Title><AlertDialog.Description className="dialog-description">{description}</AlertDialog.Description><div className="dialog-actions"><AlertDialog.Cancel asChild><Button variant="outline">Отмена</Button></AlertDialog.Cancel><AlertDialog.Action asChild><Button onClick={onConfirm}>Подтвердить</Button></AlertDialog.Action></div></AlertDialog.Content></AlertDialog.Portal></AlertDialog.Root>
}
