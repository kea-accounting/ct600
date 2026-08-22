import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CheckIcon, CopyIcon, KeyRoundIcon, LoaderCircleIcon, PlusIcon, Trash2Icon } from 'lucide-react'
import { useState } from 'react'
import { toast } from 'sonner'

import { createKey, deleteKey } from '@/lib/api'
import { apiKeysOptions } from '@/lib/queries'
import type { ApiKeyCreated } from '@/lib/types'
import { formatDateTime } from '@/lib/format'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

function CreateKeyDialog() {
  const queryClient = useQueryClient()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState('')
  const [created, setCreated] = useState<ApiKeyCreated | null>(null)
  const [copied, setCopied] = useState(false)

  const createMutation = useMutation({
    mutationFn: createKey,
    onSuccess: (key) => {
      setCreated(key)
      queryClient.invalidateQueries({ queryKey: apiKeysOptions.queryKey })
    },
    onError: (error: Error) => {
      toast.error('Could not create key', { description: error.message })
    },
  })

  const close = () => {
    setOpen(false)
    setName('')
    setCreated(null)
    setCopied(false)
  }

  const copyValue = async () => {
    if (!created) return
    await navigator.clipboard.writeText(created.value)
    setCopied(true)
    toast.success('Key copied to clipboard')
  }

  return (
    <Dialog open={open} onOpenChange={(next) => (next ? setOpen(true) : close())}>
      <DialogTrigger render={<Button />}>
        <PlusIcon />
        Create API key
      </DialogTrigger>
      <DialogContent>
        {created ? (
          <>
            <DialogHeader>
              <DialogTitle>Key created</DialogTitle>
              <DialogDescription>
                Copy it now — for security it can never be shown again.
              </DialogDescription>
            </DialogHeader>
            <div className="space-y-3">
              <div className="flex items-center gap-2">
                <Input readOnly value={created.value} className="font-mono text-xs" />
                <Button variant="outline" size="icon" onClick={() => void copyValue()}>
                  {copied ? <CheckIcon className="text-emerald-600" /> : <CopyIcon />}
                </Button>
              </div>
              <p className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-xs text-amber-900">
                Store this key somewhere safe (e.g. a secrets manager). Kea only keeps an
                obfuscated copy and cannot recover it.
              </p>
            </div>
            <DialogFooter>
              <Button onClick={close}>Done</Button>
            </DialogFooter>
          </>
        ) : (
          <>
            <DialogHeader>
              <DialogTitle>Create an API key</DialogTitle>
              <DialogDescription>
                Keys authenticate programmatic access to the Kea API for this organisation.
              </DialogDescription>
            </DialogHeader>
            <div className="grid gap-2">
              <Label htmlFor="key-name">Key name</Label>
              <Input
                id="key-name"
                placeholder="e.g. CI pipeline"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <DialogFooter>
              <Button variant="outline" onClick={close}>
                Cancel
              </Button>
              <Button
                disabled={name.trim().length === 0 || createMutation.isPending}
                onClick={() => createMutation.mutate(name.trim())}
              >
                {createMutation.isPending && <LoaderCircleIcon className="animate-spin" />}
                Create key
              </Button>
            </DialogFooter>
          </>
        )}
      </DialogContent>
    </Dialog>
  )
}

export function ApiKeysPage() {
  const queryClient = useQueryClient()
  const keys = useQuery(apiKeysOptions)
  const [pendingDelete, setPendingDelete] = useState<{ id: string; name: string } | null>(null)

  const deleteMutation = useMutation({
    mutationFn: deleteKey,
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: apiKeysOptions.queryKey })
      toast.success('Key deleted')
    },
    onError: (error: Error) => {
      toast.error('Could not delete key', { description: error.message })
    },
  })

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">API keys</h1>
          <p className="text-muted-foreground text-sm">
            Manage programmatic access to the Kea API.
          </p>
        </div>
        <CreateKeyDialog />
      </div>

      {keys.isLoading ? (
        <div className="space-y-2">
          {Array.from({ length: 3 }).map((_, i) => (
            <Skeleton key={i} className="h-12 w-full" />
          ))}
        </div>
      ) : keys.data && keys.data.length > 0 ? (
        <div className="rounded-lg border bg-card shadow-sm">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>Key</TableHead>
                <TableHead>Created</TableHead>
                <TableHead>Last used</TableHead>
                <TableHead className="w-12" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {keys.data.map((key) => (
                <TableRow key={key.id}>
                  <TableCell className="font-medium">{key.name}</TableCell>
                  <TableCell className="font-mono text-xs">{key.obfuscated_value}</TableCell>
                  <TableCell className="text-muted-foreground">
                    {formatDateTime(key.created_at)}
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    {key.last_used_at ? formatDateTime(key.last_used_at) : 'Never'}
                  </TableCell>
                  <TableCell>
                    <Button
                      variant="ghost"
                      size="icon"
                      aria-label={`Delete ${key.name}`}
                      onClick={() => setPendingDelete({ id: key.id, name: key.name })}
                    >
                      <Trash2Icon className="text-destructive" />
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      ) : (
        <div className="flex flex-col items-center gap-3 rounded-lg border border-dashed py-16 text-center">
          <KeyRoundIcon className="text-muted-foreground size-6" />
          <div>
            <p className="font-medium">No API keys</p>
            <p className="text-muted-foreground text-sm">
              Create a key to call the Kea API from your own tooling.
            </p>
          </div>
          <CreateKeyDialog />
        </div>
      )}

      <AlertDialog
        open={pendingDelete !== null}
        onOpenChange={(next) => !next && setPendingDelete(null)}
      >
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Delete “{pendingDelete?.name}”?</AlertDialogTitle>
            <AlertDialogDescription>
              Anything using this key will lose access immediately. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              className="bg-destructive text-destructive-foreground hover:bg-destructive/90"
              disabled={deleteMutation.isPending}
              onClick={() => {
                if (pendingDelete) deleteMutation.mutate(pendingDelete.id)
                setPendingDelete(null)
              }}
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}
