"use client";

import { useRef, useState } from "react";
import type { BankAccountResponse } from "@/lib/api/schema";
import { useBankAccounts, usePayrollMutations } from "@/lib/hooks/payroll";
import { useToast } from "@/lib/toast/ToastProvider";
import { uploadFile } from "@/lib/upload";
import { useWorkspace } from "@/lib/workspace/WorkspaceContext";
import { Button, IconButton } from "@/components/ui/Button";
import { useConfirm } from "@/components/ui/Confirm";
import { Badge, EmptyState, ErrorState, Skeleton } from "@/components/ui/feedback";
import { Checkbox, Field, Input } from "@/components/ui/form";
import { Modal } from "@/components/ui/Modal";
import { IconEdit, IconPlus, IconQr, IconTrash, IconWallet } from "@/components/icons";
import { useT } from "@/lib/i18n";

/** Suggestions only: any name may be typed. */
const BANKS = ["Vietcombank", "VietinBank", "BIDV", "Agribank", "Techcombank", "MB Bank", "ACB", "VPBank", "TPBank", "Sacombank", "HDBank", "VIB", "SHB", "MSB", "SeABank", "OCB", "LPBank", "Eximbank", "Nam A Bank", "Bac A Bank", "Cake", "Timo"];

export function AccountLine({ a }: { a: BankAccountResponse }) {
  const t = useT().payroll;
  const [qr, setQr] = useState(false);
  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-2 text-[13px] font-medium text-ink">{a.bankName} <span className="font-mono">{a.accountNumber}</span>{a.isPrimary && <Badge tone="success">{t.primary}</Badge>}</p>
        <p className="truncate text-[12px] text-ink-muted">{a.accountHolder}{a.branch && `, ${a.branch}`}</p>
      </div>
      {a.qrUrl && <Button size="sm" aria-label={t.qrShow(`${a.bankName} ${a.accountNumber}`)} onClick={() => setQr(true)}><IconQr size={14} /> {t.qr}</Button>}
      {qr && (
        <Modal open onClose={() => setQr(false)} title={a.bankName} description={`${a.accountNumber} · ${a.accountHolder}`} width={420}>
          <QrPicture url={a.qrUrl} className="mx-auto max-h-[60vh] w-full" />
        </Modal>
      )}
    </div>
  );
}

/** On white, so that dark mode doesn't stop a camera from reading it. */
function QrPicture({ url, className }: { url: string; className: string }) {
  // eslint-disable-next-line @next/next/no-img-element
  return <img src={url} alt={useT().payroll.qr} className={`rounded-lg bg-white object-contain ${className}`} />;
}

/** The caller's bank accounts: one primary, the rest secondary. */
export function BankAccounts() {
  const { workspaceId } = useWorkspace();
  const t = useT().payroll;
  const q = useBankAccounts(workspaceId);
  const { saveAccount, deleteAccount } = usePayrollMutations(workspaceId);
  const toast = useToast();
  const confirm = useConfirm();
  const [editing, setEditing] = useState<BankAccountResponse | "new" | null>(null);
  const list = q.data ?? [];

  const remove = async (a: BankAccountResponse) => {
    if (!(await confirm({ title: t.removeAccount, message: `${a.bankName} ${a.accountNumber}`, danger: true, confirmLabel: t.remove }))) return;
    deleteAccount.mutate(a.id, { onError: (e) => toast.error(e) });
  };

  return (
    <section aria-labelledby="bank" className="rounded-xl border border-line bg-surface shadow-sm">
      <div className="flex items-start gap-3 border-b border-line px-5 py-3">
        <div className="min-w-0 flex-1">
          <h2 id="bank" className="text-[14px] font-semibold">{t.accounts}</h2>
          <p className="text-[12.5px] text-ink-muted">{t.accountsHint}</p>
        </div>
        <Button size="sm" onClick={() => setEditing("new")}><IconPlus size={13} /> {t.addAccount}</Button>
      </div>
      {q.isLoading && <div className="p-4"><Skeleton className="h-16" /></div>}
      {q.isError && <div className="p-4"><ErrorState error={q.error} onRetry={() => q.refetch()} /></div>}
      {q.data && list.length === 0 && <EmptyState icon={<IconWallet size={26} />} title={t.noAccounts} description={t.noAccountsMine} className="py-8" />}
      <ul>
        {list.map((a) => (
          <li key={a.id} className="flex flex-wrap items-center gap-2 border-b border-line-row px-5 py-3 last:border-b-0">
            <AccountLine a={a} />
            {!a.isPrimary && <Button size="sm" variant="ghost" disabled={saveAccount.isPending} onClick={() => saveAccount.mutate({ id: a.id, body: { ...a, isPrimary: true } }, { onError: (e) => toast.error(e) })}>{t.makePrimary}</Button>}
            <IconButton label={`${t.editAccount} ${a.accountNumber}`} variant="ghost" size="sm" onClick={() => setEditing(a)}><IconEdit size={14} /></IconButton>
            <IconButton label={`${t.remove} ${a.accountNumber}`} variant="ghost" size="sm" onClick={() => remove(a)}><IconTrash size={14} /></IconButton>
          </li>
        ))}
      </ul>
      {editing && (
        <AccountModal
          account={editing === "new" ? null : editing}
          first={list.length === 0}
          busy={saveAccount.isPending}
          onClose={() => setEditing(null)}
          onSave={(body) => saveAccount.mutate({ id: editing === "new" ? undefined : editing.id, body }, { onSuccess: () => (setEditing(null), toast.success(t.saved)), onError: (e) => toast.error(e) })}
        />
      )}
    </section>
  );
}

function AccountModal({ account, first, busy, onClose, onSave }: { account: BankAccountResponse | null; first: boolean; busy: boolean; onClose: () => void; onSave: (b: Omit<BankAccountResponse, "id">) => void }) {
  const t = useT().payroll;
  const [v, setV] = useState({ bankName: account?.bankName ?? "", accountNumber: account?.accountNumber ?? "", accountHolder: account?.accountHolder ?? "", branch: account?.branch ?? "" });
  const [primary, setPrimary] = useState(account?.isPrimary ?? first);
  const [tried, setTried] = useState(false);
  const [qrUrl, setQrUrl] = useState(account?.qrUrl ?? "");
  const [uploading, setUploading] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);
  const toast = useToast();
  const pickQr = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = ""; // the same file can be picked again
    if (!file) return;
    setUploading(true);
    try {
      setQrUrl((await uploadFile(file, "bank_qr")).fileUrl);
    } catch (err) {
      toast.error(err);
    } finally {
      setUploading(false);
    }
  };
  // The only account, or the current primary, stays primary: another one has to take over.
  const locked = first || !!account?.isPrimary;
  const missing = (k: "bankName" | "accountNumber" | "accountHolder") => (tried && !v[k].trim() ? t.required : null);
  const set = (k: keyof typeof v) => (e: React.ChangeEvent<HTMLInputElement>) => setV((x) => ({ ...x, [k]: e.target.value }));
  const submit = () => {
    setTried(true);
    if (uploading || !v.bankName.trim() || !v.accountNumber.trim() || !v.accountHolder.trim()) return;
    onSave({ ...v, isPrimary: primary, qrUrl });
  };
  return (
    <Modal open onClose={onClose} title={account ? t.editAccount : t.addAccount} footer={<Button variant="primary" loading={busy} disabled={uploading} onClick={submit}>{t.save}</Button>}>
      <form onSubmit={(e) => (e.preventDefault(), submit())} className="flex flex-col gap-3">
        <Field label={t.bankName} required error={missing("bankName")}>{(p) => <Input {...p} list="bank-names" autoComplete="off" maxLength={100} value={v.bankName} onChange={set("bankName")} />}</Field>
        <datalist id="bank-names">{BANKS.map((b) => <option key={b} value={b} />)}</datalist>
        <Field label={t.accountNumber} required error={missing("accountNumber")}>{(p) => <Input {...p} autoComplete="off" className="font-mono" maxLength={34} value={v.accountNumber} onChange={set("accountNumber")} />}</Field>
        <Field label={t.accountHolder} required error={missing("accountHolder")}>{(p) => <Input {...p} autoComplete="off" maxLength={100} value={v.accountHolder} onChange={set("accountHolder")} />}</Field>
        <Field label={t.branch}>{(p) => <Input {...p} autoComplete="off" maxLength={100} value={v.branch} onChange={set("branch")} />}</Field>
        <div className="flex items-center gap-3">
          {qrUrl
            ? <QrPicture url={qrUrl} className="h-24 w-24 shrink-0 border border-line" />
            : <span className="grid h-24 w-24 shrink-0 place-items-center rounded-lg border border-dashed border-line text-ink-faint"><IconQr size={30} /></span>}
          <div className="flex min-w-0 flex-col items-start gap-1.5">
            <p className="text-[12.5px] font-medium text-ink">{t.qr}</p>
            <p className="text-[12px] text-ink-muted">{t.qrHint}</p>
            <input ref={fileRef} type="file" accept="image/png,image/jpeg,image/webp,image/gif" className="sr-only" tabIndex={-1} aria-label={t.qrAdd} onChange={pickQr} />
            <div className="flex flex-wrap gap-1.5">
              <Button size="sm" loading={uploading} onClick={() => fileRef.current?.click()}>{qrUrl ? t.qrChange : t.qrAdd}</Button>
              {qrUrl && !uploading && <Button size="sm" variant="ghost" onClick={() => setQrUrl("")}>{t.qrRemove}</Button>}
            </div>
          </div>
        </div>
        <Checkbox label={t.isPrimary} checked={primary} disabled={locked} onChange={(e) => setPrimary(e.target.checked)} />
        <button type="submit" className="hidden" aria-hidden="true" tabIndex={-1} />
      </form>
    </Modal>
  );
}
