"use client"

import * as React from "react"
import { Popover as PopoverPrimitive } from "radix-ui"

import { cn } from "@/lib/utils"
import { useWorkspacePortalContainer } from "@/components/ui/dialog"

// Canvas gestures cancel pointerdown, and Chrome then skips the click Radix uses to close a popover.
function relaySuppressedPopoverClick() {
  if (typeof window === "undefined") return
  const flag = "orafoPopoverDismissRelay"
  const view = window as Window & { [flag]?: boolean }
  if (view[flag]) return
  view[flag] = true
  window.addEventListener("pointerdown", (event) => {
    if (event.button !== 0 || !event.defaultPrevented) return
    const target = event.target
    if (!(target instanceof Element) || !target.closest(".free-stage")) return
    if (!document.querySelector("[data-slot=popover-content]")) return
    let sawClick = false
    const watch = () => { sawClick = true }
    window.addEventListener("click", watch, { capture: true, once: true })
    window.setTimeout(() => {
      window.removeEventListener("click", watch, true)
      if (sawClick || !target.isConnected) return
      target.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }))
    }, 0)
  })
}

function Popover({
  ...props
}: React.ComponentProps<typeof PopoverPrimitive.Root>) {
  return <PopoverPrimitive.Root data-slot="popover" {...props} />
}

function PopoverTrigger({
  ...props
}: React.ComponentProps<typeof PopoverPrimitive.Trigger>) {
  return <PopoverPrimitive.Trigger data-slot="popover-trigger" {...props} />
}

function PopoverContent({
  className,
  align = "center",
  sideOffset = 4,
  ...props
}: React.ComponentProps<typeof PopoverPrimitive.Content>) {
  const workspaceContainer = useWorkspacePortalContainer()
  relaySuppressedPopoverClick()
  return (
    <PopoverPrimitive.Portal container={workspaceContainer}>
      <PopoverPrimitive.Content
        data-slot="popover-content"
        align={align}
        sideOffset={sideOffset}
        className={cn(
          "z-50 w-72 origin-(--radix-popover-content-transform-origin) rounded-md border bg-popover p-4 text-popover-foreground shadow-md outline-hidden data-[side=bottom]:slide-in-from-top-2 data-[side=left]:slide-in-from-right-2 data-[side=right]:slide-in-from-left-2 data-[side=top]:slide-in-from-bottom-2 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95",
          className
        )}
        {...props}
      />
    </PopoverPrimitive.Portal>
  )
}

function PopoverAnchor({
  ...props
}: React.ComponentProps<typeof PopoverPrimitive.Anchor>) {
  return <PopoverPrimitive.Anchor data-slot="popover-anchor" {...props} />
}

function PopoverHeader({ className, ...props }: React.ComponentProps<"div">) {
  return (
    <div
      data-slot="popover-header"
      className={cn("flex flex-col gap-1 text-sm", className)}
      {...props}
    />
  )
}

function PopoverTitle({ className, ...props }: React.ComponentProps<"h2">) {
  return (
    <div
      data-slot="popover-title"
      className={cn("font-medium", className)}
      {...props}
    />
  )
}

function PopoverDescription({
  className,
  ...props
}: React.ComponentProps<"p">) {
  return (
    <p
      data-slot="popover-description"
      className={cn("text-muted-foreground", className)}
      {...props}
    />
  )
}

export {
  Popover,
  PopoverTrigger,
  PopoverContent,
  PopoverAnchor,
  PopoverHeader,
  PopoverTitle,
  PopoverDescription,
}
