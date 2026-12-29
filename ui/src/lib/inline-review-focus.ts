import { useLayoutEffect, useRef, type FocusEvent } from 'react'

type DraftField = { label: string | null; id: string; name: string | null; index: number }
const draftFields = (root: HTMLElement) => Array.from(root.querySelectorAll<HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement>('fieldset input:not([type="hidden"]), fieldset select, fieldset textarea')).filter(field => !field.matches(':disabled'))

// Inline reviews replace their fields and Review button. Keep the keyboard's
// reading position within that workflow rather than leaving focus on the body.
// Mark each review heading with data-review-heading and tabIndex={-1}.
export function useInlineReviewFocus(review: boolean) {
  const ref = useRef<HTMLDivElement>(null)
  const previous = useRef(review)
  const lastField = useRef<DraftField | null>(null)
  const onFocusCapture = (event: FocusEvent<HTMLDivElement>) => {
    if (review || !ref.current) return
    const fields = draftFields(ref.current)
    const index = fields.indexOf(event.target as HTMLInputElement)
    if (index >= 0) lastField.current = { label: event.target.getAttribute('aria-label'), id: event.target.id, name: event.target.getAttribute('name'), index }
  }
  useLayoutEffect(() => {
    if (previous.current === review) return
    previous.current = review
    const root = ref.current
    if (!root) return
    if (review) root.querySelector<HTMLElement>('[data-review-heading]')?.focus()
    else {
      const fields = draftFields(root), previousField = lastField.current
      const field = previousField ? fields.find(field => previousField.id ? field.id === previousField.id : previousField.label ? field.getAttribute('aria-label') === previousField.label : previousField.name ? field.getAttribute('name') === previousField.name : false) ?? fields[previousField.index] : fields[0]
      const target = field ?? root.querySelector<HTMLElement>('[data-review-return]')
      target?.focus()
    }
  }, [review])
  return { ref, onFocusCapture }
}
