/** The id both apps give the element that holds the page. */
export const CONTENT_ID = "page-content"

/**
 * The first stop of the Tab key (WCAG 2.4.1): jumps over the menu, which is some
 * seventeen stops long. Seen only while it has the focus.
 */
export function SkipLink({ children }: { children: string }) {
  return (
    <a
      href={`#${CONTENT_ID}`}
      className="sr-only rounded-md bg-background text-sm font-medium text-foreground shadow-md outline-2 outline-ring focus:not-sr-only focus:fixed focus:left-4 focus:top-2 focus:z-[100] focus:px-4 focus:py-2"
      onClick={(event) => {
        // The address stays as it is: a #hash would be one more step for Back.
        event.preventDefault()
        document.getElementById(CONTENT_ID)?.focus()
      }}
    >
      {children}
    </a>
  )
}
