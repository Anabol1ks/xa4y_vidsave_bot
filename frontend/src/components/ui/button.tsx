// Adapted from shadcn/ui (MIT), New York button.
import * as React from "react"
import { Slot } from "@radix-ui/react-slot"
import { cva, type VariantProps } from "class-variance-authority"
import { cn } from "../../lib/utils"
const buttonVariants = cva("inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-md text-sm font-medium transition-colors disabled:pointer-events-none disabled:opacity-50 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring", { variants: { variant: { default: "bg-primary text-primary-foreground hover:opacity-90", outline: "border border-border bg-background hover:bg-muted", ghost: "hover:bg-muted", destructive: "bg-destructive text-white hover:opacity-90" }, size: { default: "h-11 px-4", sm: "h-9 px-3", icon: "size-11" } }, defaultVariants: { variant: "default", size: "default" } })
export function Button({ className, variant, size, asChild=false, ...props }: React.ComponentProps<"button"> & VariantProps<typeof buttonVariants> & {asChild?:boolean}) {
 const Comp = asChild ? Slot : "button"
 return <Comp data-slot="button" className={cn(buttonVariants({variant,size,className}))} {...props}/>
}
