import * as React from "react"

import { cn } from "@maintainerd/maintainerd-ui"

type PreviewFrameProps = Omit<React.ComponentProps<"div">, "children"> & {
  /** The window it pretends to be, in pixels. */
  width?: number
  height?: number
  children: React.ReactNode
}

/** A page drawn at the size of a real window, made smaller to fit the space there is. */
export function PreviewFrame({ width = 1120, height = 700, className, children, ...props }: PreviewFrameProps) {
  const ref = React.useRef<HTMLDivElement>(null)
  const [scale, setScale] = React.useState(1)

  React.useLayoutEffect(() => {
    const frame = ref.current
    if (!frame || typeof ResizeObserver === "undefined") return
    const observer = new ResizeObserver(([entry]) => setScale(Math.min(1, entry.contentRect.width / width)))
    observer.observe(frame)
    return () => observer.disconnect()
  }, [width])

  return (
    <div ref={ref} data-slot="preview-frame" className={cn("w-full overflow-hidden rounded-lg border", className)} {...props}>
      <div className="mx-auto overflow-hidden" style={{ width: width * scale, height: height * scale }}>
        <div className="origin-top-left [&>*]:min-h-full" style={{ width, height, transform: `scale(${scale})` }}>
          {children}
        </div>
      </div>
    </div>
  )
}
