import { Link } from '@tanstack/react-router'
import { ArrowLeftIcon, PlugIcon } from 'lucide-react'

import { KeaLogo } from '@/components/logo'
import { ApiReferenceReact } from '@scalar/api-reference-react'
import '@scalar/api-reference-react/style.css'

// Scalar converts the Swagger 2.0 document to OpenAPI 3.x internally.
import swagger from '../../../docs/swagger.json' with { type: 'json' }

export function ApiDocsPage() {
  return (
    <div className="flex h-screen flex-col">
      <header className="flex h-14 shrink-0 items-center gap-4 border-b bg-background px-4">
        <Link to="/" className="flex items-center gap-2 font-semibold">
          <KeaLogo className="size-6" />
          Kea
        </Link>
        <span className="text-muted-foreground text-sm">API Reference</span>
        <Link
          to="/docs/mcp"
          className="text-muted-foreground hover:text-foreground flex items-center gap-1 text-sm underline-offset-4 hover:underline"
        >
          <PlugIcon className="size-4" />
          MCP Server
        </Link>
        <Link
          to="/"
          className="text-muted-foreground hover:text-foreground ml-auto flex items-center gap-1 text-sm underline-offset-4 hover:underline"
        >
          <ArrowLeftIcon className="size-4" />
          Back to app
        </Link>
      </header>
      <div className="min-h-0 flex-1">
        <ApiReferenceReact
          configuration={{
            // The app has no dark mode; keep the reference light to match.
            darkMode: false,
            spec: { content: swagger },
          }}
        />
      </div>
    </div>
  )
}



export default ApiDocsPage