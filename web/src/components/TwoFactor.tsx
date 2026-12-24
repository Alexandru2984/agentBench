import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Check, Copy, Download, KeyRound, ShieldCheck } from 'lucide-react'
import { api, jsonBody } from '../lib/api'
import { useCopy } from '../lib/hooks'
import { formatDate } from '../lib/format'
import { Badge, Button, Card, Dialog, Field, Notice } from './ui'
import { tr } from '../lib/translate'

export interface Status { available: boolean; enabled: boolean; enabled_at: string | null; recovery_codes_remaining: number }
interface Setup { secret: string; otpauth_uri: string; qr: { size: number; path: string } }
type Step = 'password' | 'scan' | 'codes' | 'disable' | 'regenerate'

const values = (event: FormEvent<HTMLFormElement>) => Object.fromEntries(new FormData(event.currentTarget).entries()) as Record<string, string>

export function TwoFactorCard() {
  const client = useQueryClient()
  const [step, setStep] = useState<Step | null>(null)
  const [setup, setSetup] = useState<Setup | null>(null)
  const [codes, setCodes] = useState<string[]>([])
  const [copied, copy] = useCopy()
  const { data } = useQuery({ queryKey: ['two-factor'], queryFn: () => api<Status>('/auth/2fa') })

  const refresh = () => {
    for (const key of ['two-factor', 'auth-sessions', 'security-events']) void client.invalidateQueries({ queryKey: [key] })
  }
  const request = useMutation({
    mutationFn: ({ path, body }: { path: string; body: Record<string, string> }) => api<Partial<Setup> & { recovery_codes?: string[] }>(`/auth/2fa/${path}`, jsonBody(body)),
    onSuccess: (result, { path }) => {
      if (path === 'setup') {
        setSetup(result as Setup)
        setStep('scan')
        return
      }
      refresh()
      if (result.recovery_codes) {
        setCodes(result.recovery_codes)
        setStep('codes')
      } else {
        close()
      }
    },
  })
  const open = (next: Step) => { request.reset(); setStep(next) }
  const close = () => { setStep(null); setSetup(null); setCodes([]); request.reset() }
  const submit = (path: string) => (event: FormEvent<HTMLFormElement>) => { event.preventDefault(); request.mutate({ path, body: values(event) }) }
  const download = () => {
    const url = URL.createObjectURL(new Blob([`${tr('AgentBench recovery codes')}\n\n${codes.join('\n')}\n`], { type: 'text/plain' }))
    const link = Object.assign(document.createElement('a'), { href: url, download: 'agentbench-recovery-codes.txt' })
    link.click()
    URL.revokeObjectURL(url)
  }
  const failure = request.isError && <div className="form-error" role="alert">{request.error.message}</div>

  return (
    <Card
      title={<span><ShieldCheck size={16} />{tr('Two-factor authentication')}</span>}
      action={data && <Badge tone={data.enabled ? 'good' : 'neutral'}>{data.enabled ? tr('On') : tr('Off')}</Badge>}
    >
      <p className="section-description">
        {data?.enabled
          ? tr('On since {date}. Recovery codes left: {count} of 10.', { date: formatDate(data.enabled_at), count: data.recovery_codes_remaining })
          : tr('Ask for a code from an authenticator app at every sign-in, so a stolen password is not enough.')}
      </p>
      {data && !data.available && !data.enabled && <Notice>{tr('Not configured on this server. The operator must set AGENTBENCH_ENCRYPTION_KEY first.')}</Notice>}
      {data?.enabled ? (
        <div className="button-row">
          <Button variant="secondary" onClick={() => open('regenerate')}><KeyRound size={15} />{tr('New recovery codes')}</Button>
          <Button variant="danger" onClick={() => open('disable')}>{tr('Turn off')}</Button>
        </div>
      ) : (
        <Button disabled={!data?.available} onClick={() => open('password')}>{tr('Turn on')}</Button>
      )}

      <Dialog open={step === 'password'} onClose={close} title={tr('Turn on two-factor authentication')}>
        <form className="form-grid" onSubmit={submit('setup')}>
          <Field label={tr('Current password')}><input name="password" type="password" autoComplete="current-password" required /></Field>
          {failure}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={close}>{tr('Cancel')}</Button><Button type="submit" disabled={request.isPending}>{tr('Continue')}</Button></div>
        </form>
      </Dialog>

      <Dialog open={step === 'scan' && !!setup} onClose={close} title={tr('Scan with your authenticator app')}>
        {setup && (
          <form className="form-grid" onSubmit={submit('enable')}>
            <svg className="qr-code" viewBox={`-4 -4 ${setup.qr.size + 8} ${setup.qr.size + 8}`} role="img" aria-label={tr('Authenticator QR code')} shapeRendering="crispEdges">
              <rect x="-4" y="-4" width={setup.qr.size + 8} height={setup.qr.size + 8} fill="#fff" />
              <path d={setup.qr.path} fill="#000" />
            </svg>
            <p className="section-description">{tr('On this device?')} <a className="text-link" href={setup.otpauth_uri}>{tr('Open your authenticator app')}</a>. {tr('You can also enter this key by hand:')}</p>
            <button type="button" className="copy-code" onClick={() => copy(setup.secret)}><code>{setup.secret.match(/.{1,4}/g)?.join(' ')}</code>{copied ? <Check size={14} /> : <Copy size={14} />}</button>
            <Field label={tr('6-digit code')}><input name="code" inputMode="numeric" autoComplete="one-time-code" pattern="[0-9 ]{6,7}" required /></Field>
            {failure}
            <div className="dialog-actions"><Button type="button" variant="secondary" onClick={close}>{tr('Cancel')}</Button><Button type="submit" disabled={request.isPending}>{tr('Verify & turn on')}</Button></div>
          </form>
        )}
      </Dialog>

      <Dialog open={step === 'codes'} onClose={close} title={tr('Save your recovery codes')}>
        <p className="section-description">{tr('Each code works once if you lose your device. They are not shown again. Your other sessions were signed out.')}</p>
        <ul className="recovery-codes">{codes.map((code) => <li key={code}><code>{code}</code></li>)}</ul>
        <div className="dialog-actions">
          <Button variant="secondary" onClick={() => copy(codes.join('\n'))}>{copied ? <Check size={15} /> : <Copy size={15} />}{copied ? tr('Copied') : tr('Copy')}</Button>
          <Button variant="secondary" onClick={download}><Download size={15} />{tr('Download')}</Button>
          <Button onClick={close}>{tr('I saved them')}</Button>
        </div>
      </Dialog>

      <Dialog open={step === 'disable' || step === 'regenerate'} onClose={close} title={step === 'disable' ? tr('Turn off two-factor authentication') : tr('Replace recovery codes')}>
        <form className="form-grid" onSubmit={submit(step === 'disable' ? 'disable' : 'recovery-codes')}>
          <Field label={tr('Current password')}><input name="password" type="password" autoComplete="current-password" required /></Field>
          <Field label={tr('Authenticator or recovery code')}><input name="code" autoComplete="one-time-code" required /></Field>
          {failure}
          <div className="dialog-actions"><Button type="button" variant="secondary" onClick={close}>{tr('Cancel')}</Button><Button type="submit" variant={step === 'disable' ? 'danger' : 'primary'} disabled={request.isPending}>{step === 'disable' ? tr('Turn off') : tr('Create new codes')}</Button></div>
        </form>
      </Dialog>
    </Card>
  )
}
