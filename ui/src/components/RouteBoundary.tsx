import { Component, type ReactNode } from 'react'
import { Button } from '@/components/ui/button'

// Keep navigation available when an on-demand route fails to load (for example,
// after an interrupted download or when an older tab references removed assets).
export class RouteBoundary extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  render() {
    if (this.state.failed) return <div role="alert" className="space-y-3">
      <h1 className="text-lg font-semibold">Page could not be loaded</h1>
      <p className="text-sm text-muted-foreground">Reload to fetch the current application, or choose another page.</p>
      <Button variant="secondary" onClick={() => window.location.reload()}>Reload application</Button>
    </div>
    return this.props.children
  }
}
