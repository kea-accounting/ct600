import { Link } from '@tanstack/react-router'
import { ArrowLeftIcon, BookOpenIcon, PlugIcon } from 'lucide-react'

import { KeaLogo } from '@/components/logo'
import { Badge } from '@/components/ui/badge'
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from '@/components/ui/card'
import { Separator } from '@/components/ui/separator'

const MCP_URL = 'https://ct600.tallstreet.com/mcp/sse'

function CodeBlock({ children }: { children: string }) {
  return (
    <pre className="bg-muted text-muted-foreground overflow-x-auto rounded-lg p-4 font-mono text-xs leading-relaxed">
      {children}
    </pre>
  )
}

function Section({
  title,
  description,
  children,
}: {
  title: string
  description?: string
  children: React.ReactNode
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{title}</CardTitle>
        {description && <CardDescription>{description}</CardDescription>}
      </CardHeader>
      <CardContent className="space-y-4 text-sm">{children}</CardContent>
    </Card>
  )
}

const TOOLS: Array<{ name: string; args: string; description: string }> = [
  {
    name: 'get_health',
    args: '—',
    description: 'Health status and version of the Kea API.',
  },
  {
    name: 'list_filings',
    args: '—',
    description: 'List your organisation’s filings, newest first (id, company, status, environment).',
  },
  {
    name: 'get_filing_status',
    args: 'filing_id',
    description: 'Full record for one filing: lifecycle status, HMRC status, correlation id.',
  },
  {
    name: 'create_ct600_filing',
    args: 'payload',
    description:
      'Submit a CT600 filing. payload is the CT600Request JSON — the same body as POST /api/v1/filings/ct600. Use "dry_run": true to preview the iXBRL document without transmitting.',
  },
  {
    name: 'list_documents',
    args: 'filing_id',
    description: 'List the documents produced for a filing.',
  },
  {
    name: 'explain_errors',
    args: 'error_code',
    description:
      'Explain an HMRC error code (e.g. 1046, 1608, 3304) with actionable remediation steps.',
  },
]

export function McpDocsPage() {
  return (
    <div className="flex h-screen flex-col">
      <header className="flex h-14 shrink-0 items-center gap-4 border-b bg-background px-4">
        <Link to="/" className="flex items-center gap-2 font-semibold">
          <KeaLogo className="size-6" />
          Kea
        </Link>
        <span className="text-muted-foreground flex items-center gap-2 text-sm">
          <PlugIcon className="size-4" />
          MCP Server
        </span>
        <Link
          to="/docs"
          className="text-muted-foreground hover:text-foreground ml-auto flex items-center gap-1 text-sm underline-offset-4 hover:underline"
        >
          <BookOpenIcon className="size-4" />
          API Reference
        </Link>
        <Link
          to="/"
          className="text-muted-foreground hover:text-foreground flex items-center gap-1 text-sm underline-offset-4 hover:underline"
        >
          <ArrowLeftIcon className="size-4" />
          Back to app
        </Link>
      </header>

      <div className="min-h-0 flex-1 overflow-y-auto">
        <div className="mx-auto max-w-3xl space-y-6 p-6 pb-16">
          <div>
            <h1 className="text-2xl font-semibold tracking-tight">
              Model Context Protocol (MCP) server
            </h1>
            <p className="text-muted-foreground mt-2 text-sm">
              Kea ships an MCP server that lets coding agents (Claude Code, Cursor, VS Code,
              Codex CLI, …) call the filing API directly: list filings, submit a CT600 preview
              or live filing, poll HMRC status, and decode HMRC error codes — scoped to your
              organisation by the API key you connect with.
            </p>
          </div>

          <Section title="Endpoint" description="Server-Sent Events (SSE) transport.">
            <CodeBlock>{MCP_URL}</CodeBlock>
            <p className="text-muted-foreground">
              For local development the same server is available at{' '}
              <code className="font-mono text-xs">http://localhost:8080/mcp/sse</code> when you
              run the Go backend locally.
            </p>
            <Separator />
            <div>
              <h3 className="font-medium">Authentication</h3>
              <p className="text-muted-foreground mt-1">
                Every connection must present a Kea API key (created under{' '}
                <strong>API Keys</strong> in this app) as a bearer token:
              </p>
            </div>
            <CodeBlock>{'Authorization: Bearer <your-api-key>'}</CodeBlock>
            <p className="text-muted-foreground">
              Keys containing <code className="font-mono text-xs">test</code> file to the HMRC
              sandbox; other keys file live. Live filings additionally require{' '}
              <code className="font-mono text-xs">"confirmation": "FILE_LIVE"</code> in the
              payload, so an agent can never go live by accident.
            </p>
          </Section>

          <Section title="Claude Code">
            <CodeBlock>{`claude mcp add --transport sse kea \\
  ${MCP_URL} \\
  --header "Authorization: Bearer YOUR_API_KEY"`}</CodeBlock>
            <p className="text-muted-foreground">
              Verify with <code className="font-mono text-xs">claude mcp list</code>, then ask:
              “List my Kea filings”.
            </p>
          </Section>

          <Section title="Cursor" description="Add to ~/.cursor/mcp.json (or the project .cursor/mcp.json).">
            <CodeBlock>{`{
  "mcpServers": {
    "kea": {
      "url": "${MCP_URL}",
      "headers": {
        "Authorization": "Bearer YOUR_API_KEY"
      }
    }
  }
}`}</CodeBlock>
          </Section>

          <Section title="VS Code (Copilot)" description="Add to .vscode/mcp.json in your workspace.">
            <CodeBlock>{`{
  "servers": {
    "kea": {
      "type": "sse",
      "url": "${MCP_URL}",
      "headers": {
        "Authorization": "Bearer \${input:kea_api_key}"
      }
    }
  },
  "inputs": [
    {
      "id": "kea_api_key",
      "type": "promptString",
      "description": "Kea API key",
      "password": true
    }
  ]
}`}</CodeBlock>
          </Section>

          <Section
            title="Codex CLI and other stdio-only harnesses"
            description="Harnesses that only launch local stdio servers can bridge to Kea with mcp-remote."
          >
            <CodeBlock>{`# ~/.codex/config.toml
[mcp_servers.kea]
command = "npx"
args = [
  "-y", "mcp-remote@latest",
  "${MCP_URL}",
  "--header", "Authorization: Bearer YOUR_API_KEY"
]`}</CodeBlock>
            <p className="text-muted-foreground">
              The same <code className="font-mono text-xs">mcp-remote</code> bridge works for any
              MCP client that supports command-based servers (Claude Desktop, Windsurf, Gemini
              CLI, opencode, …).
            </p>
          </Section>

          <Section
            title="Tools"
            description="Every tool returns the same JSON envelopes as the REST API, so agents can reuse the API reference for request shapes."
          >
            <div className="overflow-x-auto rounded-lg border">
              <table className="w-full text-left text-sm">
                <thead className="bg-muted/50 text-muted-foreground">
                  <tr>
                    <th className="px-4 py-2 font-medium">Tool</th>
                    <th className="px-4 py-2 font-medium">Arguments</th>
                    <th className="px-4 py-2 font-medium">What it does</th>
                  </tr>
                </thead>
                <tbody>
                  {TOOLS.map((tool) => (
                    <tr key={tool.name} className="border-t">
                      <td className="px-4 py-2 font-mono text-xs whitespace-nowrap">
                        {tool.name}
                      </td>
                      <td className="text-muted-foreground px-4 py-2 font-mono text-xs">
                        {tool.args}
                      </td>
                      <td className="px-4 py-2">{tool.description}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Section>

          <Section title="Example prompts">
            <ul className="text-muted-foreground list-disc space-y-2 pl-5">
              <li>“List my filings and tell me which ones are still pending.”</li>
              <li>
                “Dry-run a CT600 for company 12345678, period 2024-04-01 to 2025-03-31, turnover
                £250,000, fixed assets £100,000, declarant Jane Doe (Director) — save the iXBRL
                to filing-preview.xhtml.”
              </li>
              <li>“HMRC rejected our filing with error 1608 — what does that mean?”</li>
              <li>“Poll filing fil_live_ab12… every minute until it is ACCEPTED or REJECTED.”</li>
            </ul>
            <div className="flex items-center gap-2">
              <Badge variant="outline">dry_run</Badge>
              <span className="text-muted-foreground text-xs">
                Previews never transmit and need no Idempotency-Key — let agents iterate on the
                document safely before submitting.
              </span>
            </div>
          </Section>

          <Section title="Safety notes">
            <ul className="text-muted-foreground list-disc space-y-2 pl-5">
              <li>Treat the API key like a secret; scope agents to test keys where possible.</li>
              <li>
                Submissions via MCP are real API calls: sandbox keys short-circuit into the HMRC
                test service, live keys file for real once{' '}
                <code className="font-mono text-xs">FILE_LIVE</code> confirmation is present.
              </li>
              <li>
                Unlike direct REST calls, tool calls are not retried automatically — check{' '}
                <code className="font-mono text-xs">get_filing_status</code> after submitting.
              </li>
            </ul>
          </Section>
        </div>
      </div>
    </div>
  )
}

export default McpDocsPage
